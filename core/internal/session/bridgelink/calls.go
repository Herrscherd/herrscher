package bridgelink

import (
	"context"
	"sync"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/compactwire"
	"github.com/Herrscherd/herrscher/core/historywire"
	"github.com/Herrscherd/herrscher/core/probewire"
)

type waiter struct {
	answers chan contracts.Event
	gone    chan struct{}
	full    chan struct{}
}

type calls struct {
	wake chan struct{}

	mu      sync.Mutex
	open    map[string]waiter
	ceiling bool
	stopped bool
}

func newCalls() *calls {
	return &calls{wake: make(chan struct{}, 1), open: make(map[string]waiter)}
}

func (c *calls) begin(call string) waiter {
	c.mu.Lock()
	defer c.mu.Unlock()
	opened := waiter{answers: make(chan contracts.Event), gone: make(chan struct{}), full: make(chan struct{})}
	c.open[call] = opened
	select {
	case c.wake <- struct{}{}:
	default:
	}
	return opened
}

func (c *calls) end(call string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	opened, ok := c.open[call]
	if !ok {
		return
	}
	delete(c.open, call)
	close(opened.gone)
}

func (c *calls) wantFrames(waiting int) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.ceiling = waiting >= Ceiling
	if c.ceiling {
		for call, opened := range c.open {
			close(opened.full)
			delete(c.open, call)
		}
	}
	return waiting < Backlog || len(c.open) > 0
}

func (c *calls) admit() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.stopped {
		return ErrStopped
	}
	if c.ceiling {
		return ErrFull
	}
	return nil
}

func (c *calls) stop() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.stopped = true
}

func (c *calls) route(ctx context.Context, frame contracts.Event) bool {
	c.mu.Lock()
	opened, ok := c.open[frame.Who]
	c.mu.Unlock()
	if !ok {
		return true
	}
	select {
	case opened.answers <- frame:
		return true
	case <-opened.gone:
		return true
	case <-ctx.Done():
		return false
	}
}

func isAnswer(eventType string) bool {
	switch eventType {
	case compactwire.EventProgress, compactwire.EventResult, compactwire.EventError:
		return true
	}
	return probewire.IsFrame(eventType) || historywire.IsFrame(eventType)
}
