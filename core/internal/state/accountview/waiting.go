package accountview

import (
	"github.com/Herrscherd/herrscher/core/health"
	"github.com/Herrscherd/herrscher/core/internal/session/signinwait"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

// Waiting returns the session on a profile of a vendor whose turns have failed for the longest time, or nil
// when none of them does.
func Waiting(failures *signinwait.Failures, sessions []state.Session, vendor, profile string, isDefault bool) *health.WaitingSession {
	onProfile := func(session *state.Session) bool {
		return !session.Archived && UsesProfile(session, vendor, profile, isDefault)
	}
	oldest, found := failures.Oldest(namesWhere(sessions, onProfile))
	if !found {
		return nil
	}
	for index := range sessions {
		if session := &sessions[index]; session.Name == oldest {
			return &health.WaitingSession{Session: session.Name, Account: session.Account}
		}
	}
	return nil
}
