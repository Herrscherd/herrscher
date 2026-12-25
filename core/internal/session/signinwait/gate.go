// Package signinwait holds a turn back until the servers it relies on are signed in.
package signinwait

import (
	"context"
	"sync"
	"time"
)

// Outcome says how the wait of a turn ended.
type Outcome uint8

// The ways a wait ends. Only Ready lets the turn run.
const (
	Ready Outcome = iota
	Interrupted
	Expired
	Stopped
)

// Needs is what a gate relies on. Pending names the servers still to sign in, and Arrival returns a
// channel closed when it is worth asking again. Ask tells people that servers wait for them, and what it
// returns takes that request back within WithdrawWait. GiveUp tells them that the turn stopped waiting
// after Limit.
type Needs struct {
	Pending      func(ctx context.Context) []string
	Arrival      func() <-chan struct{}
	Ask          func(ctx context.Context, servers []string) (withdraw func(context.Context))
	GiveUp       func(ctx context.Context, servers []string)
	Limit        time.Duration
	WithdrawWait time.Duration
}

// Gate holds the turns of one session, one at a time.
type Gate struct {
	needs Needs

	mu          sync.Mutex
	interrupted chan struct{}
}

// Open returns a gate that lets every turn through.
func Open() *Gate {
	return NewGate(Needs{Pending: func(context.Context) []string { return nil }})
}

// NewGate returns a gate that holds no turn yet.
func NewGate(needs Needs) *Gate {
	return &Gate{needs: needs}
}

// Await returns once no server is left to sign in, or once the turn must not run.
func (g *Gate) Await(ctx context.Context) Outcome {
	interrupted := g.hold()
	defer g.release()
	pending := g.needs.Pending(ctx)
	if len(pending) == 0 {
		return Ready
	}
	withdraw := g.needs.Ask(ctx, pending)
	defer func() {
		withdrawCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), g.needs.WithdrawWait)
		defer cancel()
		withdraw(withdrawCtx)
	}()
	return g.wait(ctx, interrupted)
}

// Interrupt ends the wait of the turn being held, if there is one.
func (g *Gate) Interrupt() {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.interrupted != nil {
		close(g.interrupted)
		g.interrupted = nil
	}
}

func (g *Gate) hold() <-chan struct{} {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.interrupted = make(chan struct{})
	return g.interrupted
}

func (g *Gate) release() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.interrupted = nil
}

func (g *Gate) wait(ctx context.Context, interrupted <-chan struct{}) Outcome {
	limit := time.NewTimer(g.needs.Limit)
	defer limit.Stop()
	for {
		arrival := g.needs.Arrival()
		if len(g.needs.Pending(ctx)) == 0 {
			return Ready
		}
		select {
		case <-ctx.Done():
			return Stopped
		case <-interrupted:
			return Interrupted
		case <-limit.C:
			return g.expire(ctx)
		case <-arrival:
		}
	}
}

func (g *Gate) expire(ctx context.Context) Outcome {
	remaining := g.needs.Pending(ctx)
	if len(remaining) == 0 {
		return Ready
	}
	g.needs.GiveUp(ctx, remaining)
	return Expired
}
