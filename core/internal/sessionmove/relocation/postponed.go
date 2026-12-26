package relocation

import (
	"context"
	"sync"
)

type postponedMoves struct {
	outlive func(ctx context.Context) (context.Context, context.CancelFunc)
	mu      sync.Mutex
	waiting map[string]bool
	closed  bool
	running sync.WaitGroup
}

func newPostponedMoves(lifetime context.Context) *postponedMoves {
	return &postponedMoves{
		outlive: func(ctx context.Context) (context.Context, context.CancelFunc) {
			ctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
			release := context.AfterFunc(lifetime, cancel)
			return ctx, func() {
				release()
				cancel()
			}
		},
		waiting: make(map[string]bool),
	}
}

func (p *postponedMoves) start(ctx context.Context, session string, move func(ctx context.Context)) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if refused := p.refusalHeld(session); refused != nil {
		return refused
	}
	p.waiting[session] = true
	p.running.Go(func() {
		defer p.forget(session)
		lasting, cancel := p.outlive(ctx)
		defer cancel()
		move(lasting)
	})
	return nil
}

func (p *postponedMoves) refusal(session string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.refusalHeld(session)
}

func (p *postponedMoves) refusalHeld(session string) error {
	if p.waiting[session] {
		return ErrPending
	}
	if p.closed {
		return ErrStopping
	}
	return nil
}

func (p *postponedMoves) forget(session string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.waiting, session)
}

func (p *postponedMoves) stopped() <-chan struct{} {
	p.mu.Lock()
	p.closed = true
	p.mu.Unlock()
	done := make(chan struct{})
	go func() {
		defer close(done)
		p.running.Wait()
	}()
	return done
}
