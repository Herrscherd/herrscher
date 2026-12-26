package host

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"os"
	"sync"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"

	"github.com/nats-io/nats.go"
	"google.golang.org/grpc/credentials"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	transport "github.com/Herrscherd/herrscher-transport"
	"github.com/Herrscherd/herrscher/core/internal/metrics"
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
)

// Resolver turns the registered memory plugin into a live memory: built in this process, or reached over gRPC when
// the memory runs in a process of its own.
type Resolver struct {
	messages *clitext.Messages

	remoteMemory bool
	NatsURL      string

	creds       credentials.TransportCredentials
	announceKey transport.AnnounceKey
	instance    string
	settle      time.Duration

	log     *slog.Logger
	metrics *metrics.Registry

	retryAttempts  int
	retryBudget    time.Duration
	attemptTimeout time.Duration
	dialMemory     func(context.Context) (contracts.Memory, error)
	keepListening  func(listening)
	now            func() time.Time
	sleep          func(time.Duration) <-chan time.Time

	rejectMu       sync.Mutex
	rejectionsSeen map[string]time.Time
}

// NewResolverWithTLS builds a Resolver. With remoteMemory, the memory is the one announced over NATS at natsURL,
// dialled with the mTLS settings of tlsCfg. An empty tlsCfg keeps plaintext loopback; a partial one fails with
// *transport.TLSHalfConfiguredError.
func NewResolverWithTLS(messages *clitext.Messages, remoteMemory bool, natsURL string, tlsCfg transport.TLSConfig) (*Resolver, error) {
	resolver := newResolver(messages, remoteMemory, natsURL)
	if !tlsCfg.Enabled() {
		return resolver, nil
	}
	creds, err := remoteCredentials(tlsCfg)
	if err != nil {
		return nil, err
	}
	resolver.setCredentials(creds)
	return resolver, nil
}

func newResolver(messages *clitext.Messages, remoteMemory bool, natsURL string) *Resolver {
	resolver := &Resolver{
		messages:       messages,
		remoteMemory:   remoteMemory,
		NatsURL:        natsURL,
		log:            obs.NewLogger(os.Stderr, slog.LevelInfo),
		retryAttempts:  defaultRetryAttempts,
		retryBudget:    defaultRetryBudget,
		attemptTimeout: defaultAttemptTimeout,
		now:            time.Now,
		sleep:          time.After,
		settle:         AnnounceInterval + announceMargin,
	}
	resolver.dialMemory = resolver.dialRemoteMemoryOnce
	return resolver
}

// SetLogger installs the operator logger remote-resolve diagnostics flow through
// (component=resolver is attached for filtering).
func (r *Resolver) SetLogger(l *slog.Logger) {
	r.log = l.With("component", "resolver")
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

// SetAnnounceKey installs the key that authenticates the announcements the remote
// dial accepts. Without it every remote resolve fails: the zero key is unusable.
func (r *Resolver) SetAnnounceKey(key transport.AnnounceKey) {
	r.announceKey = key
}

// SetMemoryInstance restricts the remote dial to the plugin-host that announces itself under instance. Empty accepts
// any, and two that announce themselves at once are refused.
func (r *Resolver) SetMemoryInstance(instance string) {
	r.instance = instance
}

// SetMetrics installs the registry remote-resolve attempts/failures/latency are
// recorded into.
func (r *Resolver) SetMetrics(m *metrics.Registry) {
	r.metrics = m
}

func (r *Resolver) setCredentials(c credentials.TransportCredentials) {
	r.creds = c
}

// Memory resolves the first registered memory plugin. Local: call the factory.
// Remote: dial a gRPC proxy via NATS announcements, retried within a deadline.
// Returns (nil, false, nil) when none is registered, memory stays optional,
// matching buildMemory's contract.
func (r *Resolver) Memory(ctx context.Context, plugins []contracts.Plugin, getenv func(string) string) (contracts.Memory, bool, error) {
	for idx := range plugins {
		plugin := plugins[idx]
		if plugin.Memory == nil {
			continue
		}
		if r.remoteMemory {
			return resolved(r.dialMemoryWithRetry(ctx))
		}
		cfg, err := contracts.Resolve(plugin.Manifest.Config, getenv)
		if err != nil {
			return nil, false, err
		}
		return resolved(plugin.Memory(ctx, cfg))
	}
	return nil, false, nil
}

func resolved(mem contracts.Memory, err error) (contracts.Memory, bool, error) {
	return mem, err == nil, err
}

// RemoteResolveError reports that the remote memory could not be resolved within
// the retry budget. It carries the attempts made and the elapsed time so
// the caller can degrade cleanly; Unwrap exposes the last underlying error.
type RemoteResolveError struct {
	messages *clitext.Messages
	Attempts int
	Elapsed  time.Duration
	Err      error
}

func (e *RemoteResolveError) Error() string {
	if e == nil {
		return nilErrorText
	}
	return e.Phrase(e.messages, i18n.English)
}

// Phrase returns how the remote lookup failed, after how many attempts and how long, then its cause.
func (e *RemoteResolveError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.For(lang).Text(clitext.RemoteUnavailable, map[string]any{
		"Attempts": e.Attempts,
		"Elapsed":  e.Elapsed.String(),
	}) + messages.CauseDetail(lang, e.Err)
}

func (e *RemoteResolveError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

func (r *Resolver) dialMemoryWithRetry(ctx context.Context) (contracts.Memory, error) {
	start := r.now()
	backoff := &obs.Backoff{Base: retryBackoffBase, Factor: backoffFactor, Max: retryBackoffMax, Jitter: retryJitter}
	var lastErr error
	attempt := 0
	for {
		attempt++
		r.metrics.RemoteAttempt()
		attemptStart := r.now()
		actx, cancel := context.WithTimeout(ctx, r.attemptTimeout)
		mem, err := r.dialMemory(actx)
		cancel()
		r.metrics.RemoteLatency(r.now().Sub(attemptStart))
		if err == nil {
			if attempt > 1 {
				r.log.Debug("remote memory recovered", "attempt", attempt)
			}
			return mem, nil
		}
		lastErr = err
		if errors.Is(err, errRivalMemories) {
			r.metrics.RemoteFailure()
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
	r.metrics.RemoteFailure()
	elapsed := r.now().Sub(start)
	r.log.Warn("remote memory gave up", "attempts", attempt, "elapsed", elapsed, "err", lastErr)
	return nil, &RemoteResolveError{messages: r.messages, Attempts: attempt, Elapsed: elapsed, Err: lastErr}
}

func (r *Resolver) natsURL() string {
	if r.NatsURL != "" {
		return r.NatsURL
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

func (r *Resolver) dialRemoteMemoryOnce(ctx context.Context) (contracts.Memory, error) {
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
