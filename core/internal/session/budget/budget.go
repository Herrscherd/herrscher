// Package budget holds sessions within what they may spend: it says when one must stop, what its next turn may still use, and
// changes its caps.
package budget

import (
	"log/slog"
	"slices"

	"github.com/Herrscherd/herrscher/core/internal/session/pause"
	"github.com/Herrscherd/herrscher/core/internal/session/roster"
)

// Session is what a budget knows of a session.
type Session struct {
	Name   string
	Parent string
	Caps   Caps
	Paused pause.Reason
}

// Sessions reads and records the budgets of the sessions. Cohort lists the whole tree of a session, itself included.
type Sessions interface {
	Find(name string) (Session, bool)
	Cohort(name string) []Session
	Pause(name string, reason pause.Reason) error
	Save(session Session) error
}

// Ledger tells what was spent. DaySpent covers the last 24 hours of every session, and may come with an error when only a part
// of it could be read.
type Ledger interface {
	SpentBy(session string) Spent
	DayCap() float64
	DaySpent() (float64, error)
}

// Verdict is what a session may do next: the reason that holds it, if any, and the tokens left to a turn when they are capped.
type Verdict struct {
	Reason   pause.Reason
	Headroom uint64
	Capped   bool
}

// Needs is what a budget is built on. Resume wakes the turn a session kept while it was paused.
type Needs struct {
	Sessions Sessions
	Ledger   Ledger
	Resume   func(session string)
	Log      *slog.Logger
}

// Budget weighs what sessions spend against their caps.
type Budget struct {
	needs Needs
}

// New returns the budget of the sessions of needs.
func New(needs Needs) *Budget {
	return &Budget{needs: needs}
}

// Check weighs a session before a turn, and records the pause when one of its own caps is reached.
func (b *Budget) Check(name string) Verdict {
	verdict := b.checkCaps(name)
	if verdict.Reason == 0 && b.dayCapReached() {
		verdict.Reason = pause.DayCost
	}
	return verdict
}

// Set changes the caps of one session.
func (b *Budget) Set(name string, change Change) error {
	session, found := b.needs.Sessions.Find(name)
	if !found {
		return &roster.NotFoundError{Name: name}
	}
	return b.apply(session, change)
}

// SetCohort changes the caps of every session of a tree and tells how many it holds. It stops at the first one it cannot record.
func (b *Budget) SetCohort(name string, change Change) (int, error) {
	if _, found := b.needs.Sessions.Find(name); !found {
		return 0, &roster.NotFoundError{Name: name}
	}
	cohort := b.needs.Sessions.Cohort(name)
	for _, session := range cohort {
		if err := b.apply(session, change); err != nil {
			return 0, err
		}
	}
	return len(cohort), nil
}

// WithinParent refuses a change that would let a session spend more than its parent may.
func (b *Budget) WithinParent(name string, change Change) error {
	session, found := b.needs.Sessions.Find(name)
	if !found || session.Parent == "" {
		return nil
	}
	parent, found := b.needs.Sessions.Find(session.Parent)
	if !found {
		return nil
	}
	if exceeded, ceiling, above := change.firstAbove(parent.Caps); above {
		return &AboveParentError{Session: name, Parent: parent.Name, Cap: exceeded, Ceiling: ceiling}
	}
	return nil
}

func (b *Budget) checkCaps(name string) Verdict {
	session, found := b.needs.Sessions.Find(name)
	if !found || session.Caps.limitNothing() {
		return Verdict{}
	}
	own, cohort := b.weigh(session)
	reason := session.Caps.firstReached(own, cohort)
	if reason != 0 {
		if err := b.needs.Sessions.Pause(name, reason); err != nil {
			b.needs.Log.Warn("session pause not recorded", "session", name, "reason", reason, "err", err)
		}
	}
	headroom, capped := session.Caps.headroom(own, cohort)
	return Verdict{Reason: reason, Headroom: headroom, Capped: capped}
}

func (b *Budget) dayCapReached() bool {
	limit := b.needs.Ledger.DayCap()
	if limit <= 0 {
		return false
	}
	spent, err := b.needs.Ledger.DaySpent()
	if err != nil {
		b.needs.Log.Warn("day cost cap checked on a partial usage ledger", "err", err)
	}
	return spent >= limit
}

func (b *Budget) apply(session Session, change Change) error {
	session.Caps = change.over(session.Caps)
	if b.capNoLongerHolds(session) {
		session.Paused = 0
	}
	if err := b.needs.Sessions.Save(session); err != nil {
		return &SaveError{Session: session.Name, Cause: err}
	}
	b.needs.Resume(session.Name)
	return nil
}

func (b *Budget) capNoLongerHolds(session Session) bool {
	if !slices.Contains(enforced(), session.Paused) {
		return false
	}
	own, cohort := b.weigh(session)
	return !session.Caps.reachedFor(session.Paused, own, cohort)
}

func (b *Budget) weigh(session Session) (Spent, Spent) {
	own := b.needs.Ledger.SpentBy(session.Name)
	var cohort Spent
	if !session.Caps.weighsCohort() {
		return own, cohort
	}
	for _, member := range b.needs.Sessions.Cohort(session.Name) {
		spent := b.needs.Ledger.SpentBy(member.Name)
		cohort.Cost += spent.Cost
		cohort.Tokens += spent.Tokens
	}
	return own, cohort
}
