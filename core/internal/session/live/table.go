package live

import (
	"context"
	"maps"
	"slices"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
	"github.com/Herrscherd/herrscher/core/internal/session/turnqueue"
)

// Table finds the sessions that run by their name. Its zero value is empty and ready, and it is safe for concurrent use.
type Table struct {
	mu       sync.Mutex
	running  map[string]*Session
	passing  map[string]*Session
	claimed  map[string]bool
	starting map[string]bool
}

// Register puts a session that starts in the table, in place of any other of that name.
func (t *Table) Register(session *Session) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.running == nil {
		t.running = make(map[string]*Session)
	}
	t.running[session.Name] = session
}

// Unregister takes session out of the table and tells whether it was there. A session of the same name that came after it stays.
func (t *Table) Unregister(session *Session) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.running[session.Name] != session {
		return false
	}
	delete(t.running, session.Name)
	return true
}

// Lookup returns the session that runs under name, or nil.
func (t *Table) Lookup(name string) *Session {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.running[name]
}

// Live tells whether a session runs under name.
func (t *Table) Live(name string) bool {
	return t.Lookup(name) != nil
}

// Names returns the sessions that run, in order.
func (t *Table) Names() []string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return slices.Sorted(maps.Keys(t.running))
}

// Observe lets the questions of a session that lasts a single turn find its audience.
func (t *Table) Observe(session *Session) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.passing == nil {
		t.passing = make(map[string]*Session)
	}
	t.passing[session.Name] = session
}

// Forget ends what Observe began.
func (t *Table) Forget(session *Session) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.passing[session.Name] == session {
		delete(t.passing, session.Name)
	}
}

// Asking returns the session whose audience answers the questions asked under name, or nil: the one that runs, else the one that lasts a single turn.
func (t *Table) Asking(name string) *Session {
	t.mu.Lock()
	defer t.mu.Unlock()
	if session := t.running[name]; session != nil {
		return session
	}
	return t.passing[name]
}

// Interrupt stops the turn of a session and tells whether the session runs.
func (t *Table) Interrupt(name string) bool {
	session := t.Lookup(name)
	if session == nil {
		return false
	}
	session.Engine.Interrupt()
	return true
}

// Pick sends the choice of a menu to a session and tells whether it was taken.
func (t *Table) Pick(name, value string) bool {
	session := t.Lookup(name)
	return session != nil && session.Engine.Pick(value) == nil
}

// Seed hands a task of the host to a session and tells whether it was taken.
func (t *Table) Seed(name, task string) bool {
	return t.SeedFrom(name, task, backlog.Handoff{})
}

// SeedFrom hands a task to a session, whoever it comes from, and tells whether it was taken.
func (t *Table) SeedFrom(name, task string, handoff backlog.Handoff) bool {
	session := t.Lookup(name)
	return session != nil && session.Engine.Seed(task, handoff) == nil
}

// SeedAttempt does as SeedFrom without telling the session when the task is not taken, so the caller may try again.
func (t *Table) SeedAttempt(name, task string, handoff backlog.Handoff) bool {
	session := t.Lookup(name)
	return session != nil && session.Engine.Offer(task, handoff) == nil
}

// RefuseSeed tells a session that a task attempted earlier will not come.
func (t *Table) RefuseSeed(name, task string, handoff backlog.Handoff) {
	if session := t.Lookup(name); session != nil {
		session.Engine.Refuse(task, handoff)
	}
}

// PostponeResume tells a session that its work resumes later.
func (t *Table) PostponeResume(name string) {
	session := t.Lookup(name)
	if session == nil {
		return
	}
	session.Voice.Publish(contracts.Event{T: eventwire.EventStatus, Text: session.Tongue.Text(clitext.ResumePostponed, clitext.Params{clitext.ParamName: name})})
}

// Tell gives a notice to the gateways that follow a session and tells whether the session runs.
func (t *Table) Tell(ctx context.Context, name string, notice contracts.Notice) bool {
	session := t.Lookup(name)
	if session == nil {
		return false
	}
	session.Delivery.Tell(ctx, notice)
	return true
}

// Relay gives an event to the gateways that follow a session.
func (t *Table) Relay(ctx context.Context, name string, event contracts.Event) {
	if session := t.Lookup(name); session != nil {
		session.Delivery.Relay(ctx, event)
	}
}

// HandOver moves a message that waits in from to the queue of the session named child, under text, and relays the child to
// those who follow from.
func (t *Table) HandOver(ctx context.Context, from *Session, messageID, child, text string) error {
	target := t.Lookup(child)
	if target == nil {
		return turnqueue.ErrNotWaiting
	}
	if err := from.Backlog.HandOver(messageID, target.Backlog, text); err != nil {
		return err
	}
	from.Relayed(ctx, child)
	return nil
}

// Working tells whether a turn of a session runs.
func (t *Table) Working(name string) bool {
	session := t.Lookup(name)
	return session != nil && session.Engine.Working()
}

// TurnStartedAt gives the instant the running turn of a session was opened, and whether one is.
func (t *Table) TurnStartedAt(name string) (time.Time, bool) {
	session := t.Lookup(name)
	if session == nil {
		return time.Time{}, false
	}
	return session.Engine.StartedAt()
}

// LastTurn gives how long the last turn of a session took, and whether one has ended.
func (t *Table) LastTurn(name string) (time.Duration, bool) {
	session := t.Lookup(name)
	if session == nil {
		return 0, false
	}
	return session.Engine.LastTurn()
}

// ActivityOf gives the last thought or status of the running turn of a session, and whether it has one.
func (t *Table) ActivityOf(name string) (string, bool) {
	session := t.Lookup(name)
	if session == nil {
		return "", false
	}
	return session.Engine.Activity()
}

// KeptTurnsAbandonment takes the turns a session keeps and returns what tells its audience that they are lost.
func (t *Table) KeptTurnsAbandonment(name string) func(context.Context) {
	session := t.Lookup(name)
	if session == nil {
		return func(context.Context) {}
	}
	return session.Backlog.AbandonKept()
}

// ResumableAfter tells whether a session keeps a turn that may start once reason no longer holds.
func (t *Table) ResumableAfter(reason pause.Reason) bool {
	t.mu.Lock()
	sessions := slices.Collect(maps.Values(t.running))
	t.mu.Unlock()
	return slices.ContainsFunc(sessions, func(session *Session) bool { return session.Backlog.ResumableAfter(reason) })
}
