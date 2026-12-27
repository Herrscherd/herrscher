package host

import (
	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/eventwire"
)

type sessionSurroundings struct {
	hub *hub
}

func (s sessionSurroundings) HoldPushes(session string) func() {
	return s.hub.turnPushes.Hold(session)
}

func (s sessionSurroundings) SealBacklog(session string) func() {
	driver := s.hub.sessions.Lookup(session)
	if driver == nil {
		return func() {}
	}
	return driver.Backlog.CloseForGood()
}

func (s sessionSurroundings) Forget(session string) {
	if s.hub.coordinator != nil {
		s.hub.coordinator.Forget(session)
	}
}

func (s sessionSurroundings) Closed(session, renamedTo string) {
	closed := contracts.Event{T: eventwire.EventClosed}
	if renamedTo != "" {
		s.hub.sessions.journal.Rename(session, renamedTo)
		closed.Value, closed.Text = eventwire.ClosedRenamed, renamedTo
	}
	s.hub.sessions.notices.Publish(session, closed)
}

func (s sessionSurroundings) KeepTokens(live func(session string) bool) {
	s.hub.sessions.tokens.RevokeExcept(live)
}
