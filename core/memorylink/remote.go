package memorylink

import (
	"context"
	"errors"
	"io"
	"os"
	"slices"
	"sync"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/memory"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/ctxlock"
	"github.com/Herrscherd/herrscher/core/internal/obs"
)

const livenessKey = "herrscher/liveness"

// Remote is the memory that runs in a process of its own, as the daemon and the commands reach it. It keeps one
// connection for every caller and opens another when that one stops answering.
type Remote struct {
	messages *clitext.Messages
	resolver func() (*Resolver, error)

	turn      ctxlock.Mutex
	link      *memoryLink
	listening *listening
	lastFail  dialFailure
}

type dialFailure struct {
	err error
	at  time.Time
}

// NewRemote returns the remote memory resolver finds. Nothing is resolved nor dialled before the first use.
func NewRemote(messages *clitext.Messages, resolver func() (*Resolver, error)) *Remote {
	remote := &Remote{messages: messages}
	remote.resolver = sync.OnceValues(func() (*Resolver, error) {
		resolver, err := resolver()
		if err != nil {
			return nil, err
		}
		resolver.dialMemory = remote.demandAnswer(resolver.dialMemory)
		resolver.keepListening = remote.listenUntilDropped
		return resolver, nil
	})
	return remote
}

// Close gives the kept connection back. A caller that still holds it keeps it until it is done.
func (r *Remote) Close() error {
	r.turn.Lock()
	defer r.turn.Unlock()
	r.dropLink()
	return nil
}

// Borrow lends the kept connection, opened when there is none or when it stopped answering, until the closer is closed.
func (r *Remote) Borrow(ctx context.Context) (memory.Memory, io.Closer, error) {
	link, loan, err := r.open(ctx)
	if err != nil {
		return nil, nil, err
	}
	return link.mem, loan, nil
}

func (r *Remote) open(ctx context.Context) (*memoryLink, io.Closer, error) {
	link, loan, err := r.openInTurn(ctx)
	if err != nil && errors.Is(ctx.Err(), context.Canceled) {
		return nil, nil, ctx.Err()
	}
	return link, loan, err
}

func (r *Remote) openInTurn(ctx context.Context) (*memoryLink, io.Closer, error) {
	asked := time.Now()
	resolver, err := r.resolver()
	if err != nil {
		return nil, nil, err
	}
	err = r.turn.LockContext(ctx)
	if err != nil {
		return nil, nil, r.messages.CausedFailure(i18n.English, err, clitext.RemoteWaiting, nil)
	}
	defer r.turn.Unlock()
	if link := r.link; link != nil {
		silence := checkAnswer(ctx, link.mem)
		if silence == nil {
			loan := link.lend()
			return link, loan, nil
		}
		if ctx.Err() != nil {
			return nil, nil, r.silent(link.speaker, ctx.Err())
		}
		r.dropLink()
	}
	if r.lastFail.err != nil && r.lastFail.at.After(asked) {
		return nil, nil, r.lastFail.err
	}
	mem, found, err := resolver.Memory(ctx, plugin.Default.Memories(), os.Getenv)
	if err != nil {
		r.dropWatch()
		if ctx.Err() == nil {
			r.lastFail = dialFailure{err: err, at: time.Now()}
		}
		return nil, nil, err
	}
	if !found {
		return nil, nil, ErrNoPlugin
	}
	link := newMemoryLink(mem)
	if r.listening != nil {
		link.speaker, link.refusal = r.listening.speaker, r.listening.refusal
		r.listening.start()
	}
	r.link = link
	loan := link.lend()
	return link, loan, nil
}

func (r *Remote) listenUntilDropped(opened listening) {
	r.dropWatch()
	r.listening = &opened
}

func (r *Remote) dropWatch() {
	if r.listening != nil {
		r.listening.stop()
		r.listening = nil
	}
}

func (r *Remote) dropLink() {
	r.dropWatch()
	if r.link != nil {
		r.link.retire()
		r.link = nil
	}
}

// Explain names the remote memory in cause when the connection was cut during a call.
func (r *Remote) Explain(cause error) error {
	if slices.Contains([]codes.Code{codes.Unavailable, codes.DeadlineExceeded}, status.Code(cause)) {
		return r.messages.CausedFailure(i18n.English, cause, clitext.RemoteInterrupted, nil)
	}
	return cause
}

type memoryLink struct {
	mem     memory.Memory
	speaker announcer
	refusal func() error

	mu        sync.Mutex
	borrowers int
	retired   bool
}

func newMemoryLink(mem memory.Memory) *memoryLink {
	return &memoryLink{mem: mem, refusal: func() error { return nil }}
}

func (l *memoryLink) lend() io.Closer {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.borrowers++
	return &memoryLoan{giveBack: sync.OnceFunc(l.giveBack)}
}

func (l *memoryLink) giveBack() {
	l.mu.Lock()
	l.borrowers--
	last := l.retired && l.borrowers == 0
	l.mu.Unlock()
	if last {
		obs.LogCleanup(l.mem.Close())
	}
}

func (l *memoryLink) retire() {
	l.mu.Lock()
	l.retired = true
	idle := l.borrowers == 0
	l.mu.Unlock()
	if idle {
		obs.LogCleanup(l.mem.Close())
	}
}

type memoryLoan struct {
	giveBack func()
}

func (l *memoryLoan) Close() error {
	l.giveBack()
	return nil
}

func (r *Remote) demandAnswer(dial func(context.Context) (memory.Memory, error)) func(context.Context) (memory.Memory, error) {
	return func(ctx context.Context) (memory.Memory, error) {
		mem, err := dial(ctx)
		if err != nil {
			return nil, err
		}
		if silence := silenceOf(ctx, mem); silence != nil {
			obs.LogCleanup(mem.Close())
			return nil, r.silent(r.heard(), silence)
		}
		return mem, nil
	}
}

func (r *Remote) heard() announcer {
	if r.listening == nil {
		return announcer{}
	}
	return r.listening.speaker
}

func (r *Remote) silent(speaker announcer, cause error) error {
	return r.messages.CausedFailure(i18n.English, cause, clitext.RemoteSilent, speaker.params())
}

func checkAnswer(ctx context.Context, mem memory.Memory) error {
	probe, cancel := context.WithTimeout(ctx, answerTimeout)
	defer cancel()
	return silenceOf(probe, mem)
}

func silenceOf(ctx context.Context, mem memory.Memory) error {
	_, err := mem.Recall(ctx, livenessKey, 0)
	if ctx.Err() != nil {
		return err
	}
	if slices.Contains([]codes.Code{codes.Unavailable, codes.Canceled, codes.DeadlineExceeded}, status.Code(err)) {
		return err
	}
	return nil
}
