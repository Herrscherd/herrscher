// Package turn runs the turns of one live session: it takes the next message, hands it to the agent and follows the answer to its end.
package turn

import (
	"cmp"
	"context"
	"log/slog"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
	"github.com/Herrscherd/herrscher/core/internal/session/compaction"
	"github.com/Herrscherd/herrscher/core/internal/session/delivery"
	"github.com/Herrscherd/herrscher/core/internal/session/outfiles"
	"github.com/Herrscherd/herrscher/core/internal/session/record"
	"github.com/Herrscherd/herrscher/core/internal/session/signinwait"
	"github.com/Herrscherd/herrscher/core/internal/session/voice"
)

// Counters counts the turns that start and how they end.
type Counters interface {
	TurnStarted()
	TurnCompleted()
	TurnAbandoned()
}

// Needs is what running the turns of a session asks for.
type Needs struct {
	Session string

	Link       *bridgelink.Link
	Backlog    *backlog.Backlog
	Voice      *voice.Voice
	Signature  *voice.Signature
	Tongue     *voice.Tongue
	Delivery   *delivery.Delivery
	Compaction *compaction.Runner
	SignIns    *signinwait.Gate
	Book       *record.Book
	Files      *outfiles.Box

	Allowance   func() Allowance
	KeepsAccess func() bool
	Attachments func(ctx context.Context, message gateway.Message) []string
	Recalled    func(event contracts.Event, reply contracts.ReplyEvent) contracts.ReplyEvent
	Mentions    func(ctx context.Context, inbound gateway.Inbound) []contracts.TurnMention
	Project     func(project string)
	Begun       func()
	Identify    func() string

	Counters Counters
	Now      func() time.Time
	Log      *slog.Logger
}

// Engine runs the turns of a session one after the other.
type Engine struct {
	needs Needs
	slot  *slot
}

// New returns the engine of a session, at rest until Run is called.
func New(needs Needs) *Engine {
	if needs.Allowance == nil {
		needs.Allowance = func() Allowance { return Allowance{} }
	}
	if needs.KeepsAccess == nil {
		needs.KeepsAccess = func() bool { return true }
	}
	if needs.Recalled == nil {
		needs.Recalled = func(_ contracts.Event, reply contracts.ReplyEvent) contracts.ReplyEvent { return reply }
	}
	if needs.Project == nil {
		needs.Project = func(string) {}
	}
	if needs.Begun == nil {
		needs.Begun = func() {}
	}
	if needs.Now == nil {
		needs.Now = time.Now
	}
	needs.Log = cmp.Or(needs.Log, slog.Default())
	return &Engine{needs: needs, slot: newSlot()}
}

// Run takes the waiting messages one by one until ctx ends, then closes the backlog.
func (e *Engine) Run(ctx context.Context) {
	defer e.needs.Backlog.Close(ctx)
	if err := e.needs.Link.Start(ctx); err != nil {
		e.needs.Log.Error("the bridge reader cannot start", "session", e.needs.Session, "err", err)
		return
	}
	e.needs.Backlog.FlushDropped(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-e.needs.Backlog.Dropped():
			e.needs.Backlog.FlushDropped(ctx)
		case relay := <-e.needs.Delivery.Relays():
			e.needs.Delivery.Show(ctx, relay, e.needs.Voice.Elsewhere())
		case <-e.needs.Backlog.Wakeup():
			item, waiting := e.needs.Backlog.Next()
			if waiting && !e.handle(ctx, item) {
				e.needs.Backlog.Unstarted(ctx, item)
				return
			}
		}
	}
}

func (e *Engine) handle(ctx context.Context, item backlog.Item) bool {
	if !e.slot.enter(ctx) {
		return false
	}
	defer e.slot.leave()
	e.needs.Begun()
	if item.Event.Body.Type() == contracts.EventCompactNow {
		e.needs.Compaction.Manual(ctx)
		return true
	}
	if e.needs.Backlog.DropInterrupted(ctx, item) {
		return true
	}
	taken, admitted := e.admit(ctx, item)
	if !admitted {
		return true
	}
	item.Read.Settle()
	e.needs.Compaction.Measured(0)
	taken.run(ctx)
	e.needs.Signature.Clear()
	e.slot.close(e.needs.Now())
	e.needs.Compaction.Automatic(ctx)
	return true
}

// Claim holds the turn of the session so that none starts until the returned function is called. It is refused while a turn runs.
func (e *Engine) Claim() (func(), bool) {
	return e.slot.claim()
}

// Working tells whether a turn or a compaction runs.
func (e *Engine) Working() bool {
	return e.slot.working()
}

// StartedAt gives the instant the running turn was opened, and whether one is.
func (e *Engine) StartedAt() (time.Time, bool) {
	return e.slot.openedAt()
}

// LastTurn gives how long the last turn of the session took from its opening to its end, and whether one has ended.
func (e *Engine) LastTurn() (time.Duration, bool) {
	return e.slot.lastTurn()
}

// Activity gives the last thought or status of the running turn, and whether it has one.
func (e *Engine) Activity() (string, bool) {
	return e.slot.lastActivity()
}

// AwaitRest returns once no turn runs, or when ctx ends.
func (e *Engine) AwaitRest(ctx context.Context) {
	e.slot.awaitFree(ctx)
}
