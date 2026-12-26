package relocation

import (
	"context"
	"sync"
)

type postponedMoves struct {
	begin   func() (context.Context, context.CancelFunc)
	mu      sync.Mutex
	waiting map[string]bool
	closed  bool
	running sync.WaitGroup
}

func newPostponedMoves(lifetime context.Context) *postponedMoves {
	return &postponedMoves{
		begin: func() (context.Context, context.CancelFunc) {
			return context.WithCancel(lifetime)
		},
		waiting: make(map[string]bool),
	}
}

func (p *postponedMoves) start(session string, move func(ctx context.Context)) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.waiting[session] {
		return ErrPending
	}
	if p.closed {
		return ErrStopping
	}
	p.waiting[session] = true
	p.running.Go(func() {
		defer p.forget(session)
		ctx, cancel := p.begin()
		defer cancel()
		move(ctx)
	})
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
