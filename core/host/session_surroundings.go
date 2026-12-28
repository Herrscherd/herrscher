package host

import (
	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/session/coordination"
	"github.com/Herrscherd/herrscher/core/internal/sessiongit"
)

type sessionSurroundings struct {
	pushes   *sessiongit.TurnPushes
	sessions *sessionTable
	cohorts  *coordination.Cohorts
}

func (s sessionSurroundings) HoldPushes(session string) func() {
	return s.pushes.Hold(session)
}

func (s sessionSurroundings) SealBacklog(session string) func() {
	driver := s.sessions.Lookup(session)
	if driver == nil {
		return func() {}
	}
	return driver.Backlog.CloseForGood()
}

func (s sessionSurroundings) Forget(session string) {
	s.cohorts.Forget(session)
}

func (s sessionSurroundings) Closed(session, renamedTo string) {
	closed := contracts.Event{T: eventwire.EventClosed}
	if renamedTo != "" {
		s.sessions.journal.Rename(session, renamedTo)
		closed.Value, closed.Text = eventwire.ClosedRenamed, renamedTo
	}
	s.sessions.notices.Publish(session, closed)
}

func (s sessionSurroundings) KeepTokens(live func(session string) bool) {
	s.sessions.tokens.RevokeExcept(live)
}
