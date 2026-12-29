package memorylink

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"sync"
	"time"

	"github.com/nats-io/nats.go"
	"google.golang.org/grpc/credentials"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/memory"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	transport "github.com/Herrscherd/herrscher-transport"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/obs"
)

const (
	defaultRetryAttempts  = 5
	defaultRetryBudget    = 20 * time.Second
	defaultAttemptTimeout = 8 * time.Second
	answerTimeout         = 5 * time.Second
	retryBackoffBase      = 200 * time.Millisecond
	retryBackoffMax       = 2 * time.Second
	rejectionLogInterval  = time.Minute
	backoffFactor         = 2
	retryJitter           = 0.2
)

// Resolver turns the registered memory plugin into a live memory: built in this process, or reached over gRPC when
// the memory runs in a process of its own.
type Resolver struct {
	messages *clitext.Messages

	remote  bool
	servers string

	creds       credentials.TransportCredentials
	announceKey transport.AnnounceKey
	instance    string
	settle      time.Duration

	log *slog.Logger

	retryAttempts  int
	retryBudget    time.Duration
	attemptTimeout time.Duration
	dialMemory     func(context.Context) (memory.Memory, error)
	keepListening  func(listening)
	now            func() time.Time
	sleep          func(time.Duration) <-chan time.Time

	rejectMu       sync.Mutex
	rejectionsSeen map[string]time.Time
}

// Settings is what a Resolver is built from. Remote asks for the memory announced over NATS at Servers, dialled with
// TLS: empty, it keeps plaintext loopback, partial, it fails with *transport.TLSHalfConfiguredError. Announce
// authenticates the announcements accepted, and none is under the zero key. Instance restricts the dial to the
// plugin-host that announces itself under that name; empty accepts any, and two that announce themselves at once are
// refused.
type Settings struct {
	Messages *clitext.Messages
	Log      *slog.Logger
	Remote   bool
	Servers  string
	TLS      transport.TLSConfig
	Announce transport.AnnounceKey
	Instance string
}

// NewResolver builds the Resolver of settings.
func NewResolver(settings Settings) (*Resolver, error) {
	resolver := &Resolver{
		messages:       settings.Messages,
		remote:         settings.Remote,
		servers:        settings.Servers,
		announceKey:    settings.Announce,
		instance:       settings.Instance,
		log:            settings.Log.With("component", "resolver"),
		retryAttempts:  defaultRetryAttempts,
		retryBudget:    defaultRetryBudget,
		attemptTimeout: defaultAttemptTimeout,
		now:            time.Now,
		sleep:          time.After,
		settle:         AnnounceInterval + announceMargin,
	}
	resolver.dialMemory = resolver.dialRemoteMemoryOnce
	if !settings.TLS.Enabled() {
		return resolver, nil
	}
	creds, err := remoteCredentials(settings.TLS)
	if err != nil {
		return nil, err
	}
	resolver.creds = creds
	return resolver, nil
}

func rejectionClass(err error) string {
	switch {
	case errors.Is(err, transport.ErrUnauthenticatedAnnouncement):
		return "unauthenticated"
	case errors.Is(err, transport.ErrStaleAnnouncement):
		return "stale"
	case errors.Is(err, transport.ErrOversizedAnnouncement):
		return "oversized"
	case errors.Is(err, transport.ErrMalformedAnnouncement):
		return "malformed"
	case errors.Is(err, errUnusableAnnouncement):
		return "unusable"
	case errors.Is(err, errAddrRefused):
		return "addr-refused"
	default:
		return "other"
	}
}

func (r *Resolver) warnRejectedAnnouncement(err error) {
	reason := rejectionClass(err)
	r.rejectMu.Lock()
	defer r.rejectMu.Unlock()
	if r.rejectionsSeen == nil {
		r.rejectionsSeen = make(map[string]time.Time)
	}
	now := r.now()
	if last, seen := r.rejectionsSeen[reason]; seen && now.Sub(last) < rejectionLogInterval {
		return
	}
	r.rejectionsSeen[reason] = now
	r.log.Warn("ignoring a rejected announcement", "err", err, "repeats_within", rejectionLogInterval)
}

// Memory resolves the first registered memory plugin. Local: call the factory.
// Remote: dial a gRPC proxy via NATS announcements, retried within a deadline.
// Returns (nil, false, nil) when none is registered: memory stays optional.
func (r *Resolver) Memory(ctx context.Context, plugins []plugin.Plugin, getenv func(string) string) (memory.Memory, bool, error) {
	for idx := range plugins {
		declared := plugins[idx]
		if declared.Memory == nil {
			continue
		}
		if r.remote {
			return resolved(r.dialMemoryWithRetry(ctx))
		}
		cfg, err := plugin.Resolve(declared.Manifest.Config, getenv)
		if err != nil {
			return nil, false, err
		}
		return resolved(declared.Memory(ctx, cfg))
	}
	return nil, false, nil
}

func resolved(mem memory.Memory, err error) (memory.Memory, bool, error) {
	return mem, err == nil, err
}

const nilErrorText = "<nil>"

// ResolveError reports that the remote memory could not be resolved within
// the retry budget. It carries the attempts made and the elapsed time so
// the caller can degrade cleanly; Unwrap exposes the last underlying error.
type ResolveError struct {
	messages *clitext.Messages
	Attempts int
	Elapsed  time.Duration
	Err      error
}

func (e *ResolveError) Error() string {
	if e == nil {
		return nilErrorText
	}
	return e.Phrase(e.messages, i18n.English)
}

// Phrase returns how the remote lookup failed, after how many attempts and how long, then its cause.
func (e *ResolveError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.For(lang).Text(clitext.RemoteUnavailable, map[string]any{
		"Attempts": e.Attempts,
		"Elapsed":  e.Elapsed.String(),
	}) + messages.CauseDetail(lang, e.Err)
}

func (e *ResolveError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

func (r *Resolver) dialMemoryWithRetry(ctx context.Context) (memory.Memory, error) {
	start := r.now()
	backoff := &obs.Backoff{Base: retryBackoffBase, Factor: backoffFactor, Max: retryBackoffMax, Jitter: retryJitter}
	var lastErr error
	attempt := 0
	for {
		attempt++
		actx, cancel := context.WithTimeout(ctx, r.attemptTimeout)
		mem, err := r.dialMemory(actx)
		cancel()
		if err == nil {
			if attempt > 1 {
				r.log.Debug("remote memory recovered", "attempt", attempt)
			}
			return mem, nil
		}
		lastErr = err
		if errors.Is(err, errRivalMemories) {
			r.log.Warn("remote memory refused", "err", err)
			return nil, err
		}
		if attempt >= r.retryAttempts || r.now().Sub(start) >= r.retryBudget || ctx.Err() != nil {
			break
		}
		r.log.Debug("remote memory attempt failed", "attempt", attempt, "err", err)
		select {
		case <-ctx.Done():
		case <-r.sleep(backoff.Next(0)):
		}
		if ctx.Err() != nil {
			break
		}
	}
	elapsed := r.now().Sub(start)
	r.log.Warn("remote memory gave up", "attempts", attempt, "elapsed", elapsed, "err", lastErr)
	return nil, &ResolveError{messages: r.messages, Attempts: attempt, Elapsed: elapsed, Err: lastErr}
}

func (r *Resolver) natsURL() string {
	if r.servers != "" {
		return r.servers
	}
	return nats.DefaultURL
}

func (r *Resolver) addrAllowed(addr string) bool {
	if r.creds != nil {
		return true
	}
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func (r *Resolver) dialRemoteMemoryOnce(ctx context.Context) (memory.Memory, error) {
	watch, stop, err := r.watchAnnouncements()
	if err != nil {
		return nil, err
	}
	announced, err := r.awaitMemory(ctx, watch)
	if err != nil {
		stop()
		return nil, err
	}
	mem, err := transport.DialMemory(ctx, announced, r.creds)
	if err != nil {
		stop()
		return nil, err
	}
	r.listenWhileServing(announcerOf(announced), watch, stop)
	return mem, nil
}
