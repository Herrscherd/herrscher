package oneshot

import (
	"context"
	"sync"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

// Warn tells the people who follow the session what happened, with its cause when there is one.
type Warn func(cause error, key clitext.Key, params clitext.Params)

// Gate lets the deliveries of a one-shot turn reach the session while the turn runs, and refuses the late
// ones. It is safe for concurrent use.
type Gate struct {
	mu        sync.Mutex
	deliverMu sync.Mutex
	closed    bool
	inflight  sync.WaitGroup
	refused   map[clitext.Key]bool
	session   string
	warn      Warn
}

// NewGate returns an open gate to the session.
func NewGate(session string, warn Warn) *Gate {
	return &Gate{refused: make(map[clitext.Key]bool), session: session, warn: warn}
}

// Admit runs deliver while the gate is open. Once it is shut, it warns the first time a kind of delivery
// is refused.
func (g *Gate) Admit(late clitext.Key, deliver func()) {
	g.mu.Lock()
	if !g.closed {
		g.inflight.Add(1)
		g.mu.Unlock()
		defer g.inflight.Done()
		g.deliverMu.Lock()
		defer g.deliverMu.Unlock()
		deliver()
		return
	}
	first := !g.refused[late]
	g.refused[late] = true
	g.mu.Unlock()
	if first {
		g.warn(nil, late, clitext.Params{clitext.ParamName: g.session})
	}
}

// Shut refuses the deliveries to come, and returns once those under way are done.
func (g *Gate) Shut() {
	g.mu.Lock()
	g.closed = true
	g.mu.Unlock()
	g.inflight.Wait()
}

// Events returns publish held by the gate. The queue and the answered approvals always pass: they tell
// that something is over.
func (g *Gate) Events(publish func(contracts.Event)) func(contracts.Event) {
	if publish == nil {
		return nil
	}
	return func(event contracts.Event) {
		if event.T == eventwire.EventApprovalAnswered || event.T == eventwire.EventQueue {
			publish(event)
			return
		}
		g.Admit(clitext.SeedLateEvent, func() { publish(event) })
	}
}

// Lines returns record held by the gate.
func (g *Gate) Lines(record func(transcripts.Entry) error) func(transcripts.Entry) error {
	if record == nil {
		return nil
	}
	return func(entry transcripts.Entry) error {
		var err error
		g.Admit(clitext.SeedLateTranscript, func() { err = record(entry) })
		return err
	}
}

// Tokens returns keep, which records a resume token, held by the gate.
func (g *Gate) Tokens(keep func(token string)) func(token string) {
	if keep == nil {
		return nil
	}
	return func(token string) {
		g.Admit(clitext.SeedLateResume, func() { keep(token) })
	}
}

// Spending returns record held by the gate.
func Spending[Spent any](gate *Gate, record func(context.Context, Spent)) func(context.Context, Spent) {
	if record == nil {
		return nil
	}
	return func(ctx context.Context, spent Spent) {
		gate.Admit(clitext.SeedLateUsage, func() { record(ctx, spent) })
	}
}
