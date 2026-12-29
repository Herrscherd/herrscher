package bridgelink

import (
	"context"
	"sync"

	contracts "github.com/Herrscherd/herrscher-contracts"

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
	opened, ok := c.open[CallIDOf(frame.Body)]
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

// IsAnswer tells whether a body is an answer the bridge sends to a call it was asked.
func IsAnswer(body contracts.EventBody) bool {
	switch body.(type) {
	case contracts.CompactProgressEvent, contracts.CompactResultEvent, contracts.CompactErrorEvent,
		contracts.HistoryEvent, contracts.HistoryPrunedEvent, contracts.HistoryErrorEvent,
		contracts.ContextSizesEvent:
		return true
	}
	return false
}

// CallIDOf returns the call a body belongs to, the empty string for a body that belongs to none.
func CallIDOf(body contracts.EventBody) string {
	switch body := body.(type) {
	case contracts.CompactEvent:
		return body.CallID
	case contracts.CompactProgressEvent:
		return body.CallID
	case contracts.CompactResultEvent:
		return body.CallID
	case contracts.CompactErrorEvent:
		return body.CallID
	case contracts.HistoryReadEvent:
		return body.CallID
	case contracts.HistoryEvent:
		return body.CallID
	case contracts.HistoryPruneEvent:
		return body.CallID
	case contracts.HistoryPrunedEvent:
		return body.CallID
	case contracts.HistoryErrorEvent:
		return body.CallID
	case contracts.ContextProbeEvent:
		return body.CallID
	case contracts.ContextSizesEvent:
		return body.CallID
	}
	return ""
}
