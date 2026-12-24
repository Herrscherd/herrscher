package state

import (
	"fmt"

	"github.com/Herrscherd/herrscher/core/internal/ciloop"
)

// CINudge returns the CI nudge recorded on the session.
func (s Session) CINudge() ciloop.Nudge {
	return ciloop.Nudge{Number: s.CINudgePullRequest, Attempts: s.CINudgeAttempts, Head: s.CINudgeHead}
}

// CINudgeOf returns the CI nudge recorded on the named session, and false when there is no such
// session.
func (s *State) CINudgeOf(name string) (ciloop.Nudge, bool) {
	session, ok := s.FindSession(name)
	return session.CINudge(), ok
}

// ClaimCINudge replaces the CI nudge of the named session by next only when it still holds
// prev and the pull request head recorded on the session is head, in one step under the state
// lock. It restores prev and returns the error when the state cannot be saved, and reports false
// when the record no longer holds prev or the recorded head is no longer head.
func (s *State) ClaimCINudge(name string, prev, next ciloop.Nudge, head string) (bool, error) {
	return s.compareAndSetSession(
		name,
		func(session *Session) bool { return session.CINudge() == prev && session.PullRequestHeadSHA == head },
		func(session *Session) { setSessionCINudge(session, next) },
		func(session *Session) { setSessionCINudge(session, prev) },
	)
}

// ReleaseCINudge puts prev back on the named session when it still holds reserved. On error the
// file still holds reserved, so the record in memory keeps it too.
func (s *State) ReleaseCINudge(name string, reserved, prev ciloop.Nudge) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, ok := s.sessionIndexLocked(name)
	if !ok {
		return fmt.Errorf("%w: %q", errNoSession, name)
	}
	if s.Sessions[idx].CINudge() != reserved {
		return nil
	}
	setSessionCINudge(&s.Sessions[idx], prev)
	if err := s.saveLocked(); err != nil {
		setSessionCINudge(&s.Sessions[idx], reserved)
		return err
	}
	return nil
}

func setSessionCINudge(session *Session, nudge ciloop.Nudge) {
	session.CINudgePullRequest = nudge.Number
	session.CINudgeAttempts = nudge.Attempts
	session.CINudgeHead = nudge.Head
}
