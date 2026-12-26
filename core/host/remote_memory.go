package host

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

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/obs"
)

const livenessKey = "herrscher/liveness"

// RemoteMemory is the memory that runs in a process of its own, as the daemon and the commands reach it. It keeps one
// connection for every caller and opens another when that one stops answering.
type RemoteMemory struct {
	messages *clitext.Messages
	resolver func() (*Resolver, error)

	turn      ctxMutex
	link      *memoryLink
	listening *listening
	lastFail  dialFailure
}

type dialFailure struct {
	err error
	at  time.Time
}

// NewRemoteMemory returns the remote memory resolver finds. Nothing is resolved nor dialled before the first use.
func NewRemoteMemory(messages *clitext.Messages, resolver func() (*Resolver, error)) *RemoteMemory {
	remote := &RemoteMemory{messages: messages}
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
func (r *RemoteMemory) Close() error {
	r.turn.Lock()
	defer r.turn.Unlock()
	r.dropLink()
	return nil
}

func (r *RemoteMemory) borrow(ctx context.Context) (contracts.Memory, io.Closer, error) {
	link, loan, err := r.open(ctx)
	if err != nil {
		return nil, nil, err
	}
	return link.mem, loan, nil
}

func (r *RemoteMemory) open(ctx context.Context) (*memoryLink, io.Closer, error) {
	link, loan, err := r.openInTurn(ctx)
	if err != nil && errors.Is(ctx.Err(), context.Canceled) {
		return nil, nil, ctx.Err()
	}
	return link, loan, err
}

func (r *RemoteMemory) openInTurn(ctx context.Context) (*memoryLink, io.Closer, error) {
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
	mem, found, err := resolver.Memory(ctx, contracts.Default.Memories(), os.Getenv)
	if err != nil {
		r.dropWatch()
		if ctx.Err() == nil {
			r.lastFail = dialFailure{err: err, at: time.Now()}
		}
		return nil, nil, err
	}
	if !found {
		return nil, nil, errNoMemoryPlugin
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

func (r *RemoteMemory) listenUntilDropped(opened listening) {
	r.dropWatch()
	r.listening = &opened
}

func (r *RemoteMemory) dropWatch() {
	if r.listening != nil {
		r.listening.stop()
		r.listening = nil
	}
}

func (r *RemoteMemory) dropLink() {
	r.dropWatch()
	if r.link != nil {
		r.link.retire()
		r.link = nil
	}
}

func (r *RemoteMemory) explain(cause error) error {
	if slices.Contains([]codes.Code{codes.Unavailable, codes.DeadlineExceeded}, status.Code(cause)) {
		return r.messages.CausedFailure(i18n.English, cause, clitext.RemoteInterrupted, nil)
	}
	return cause
}

type memoryLink struct {
	mem     contracts.Memory
	speaker announcer
	refusal func() error

	mu        sync.Mutex
	borrowers int
	retired   bool
}

func newMemoryLink(mem contracts.Memory) *memoryLink {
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

func (r *RemoteMemory) demandAnswer(dial func(context.Context) (contracts.Memory, error)) func(context.Context) (contracts.Memory, error) {
	return func(ctx context.Context) (contracts.Memory, error) {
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

func (r *RemoteMemory) heard() announcer {
	if r.listening == nil {
		return announcer{}
	}
	return r.listening.speaker
}

func (r *RemoteMemory) silent(speaker announcer, cause error) error {
	return r.messages.CausedFailure(i18n.English, cause, clitext.RemoteSilent, speaker.params())
}

func checkAnswer(ctx context.Context, mem contracts.Memory) error {
	probe, cancel := context.WithTimeout(ctx, answerTimeout)
	defer cancel()
	return silenceOf(probe, mem)
}

func silenceOf(ctx context.Context, mem contracts.Memory) error {
	_, err := mem.Recall(ctx, livenessKey, 0)
	if ctx.Err() != nil {
		return err
	}
	if slices.Contains([]codes.Code{codes.Unavailable, codes.Canceled, codes.DeadlineExceeded}, status.Code(err)) {
		return err
	}
	return nil
}
