package state

import "fmt"

// CINudge is what the host last told the agent of a session about the checks of its pull
// request: the number of that request, how many fix attempts were spent on it, and the head
// commit the last message named.
type CINudge struct {
	Number   int
	Attempts int
	Head     string
}

// CINudge returns the CI nudge recorded on the session.
func (s Session) CINudge() CINudge {
	return CINudge{Number: s.CINudgePullRequest, Attempts: s.CINudgeAttempts, Head: s.CINudgeHead}
}

// ClaimCINudge replaces the CI nudge of the named session by next only when it still holds
// prev and the pull request head recorded on the session is head, in one step under the state
// lock. It restores prev and returns the error when the state cannot be saved, and reports false
// when the record no longer holds prev or the recorded head is no longer head.
func (s *State) ClaimCINudge(name string, prev, next CINudge, head string) (bool, error) {
	return s.compareAndSetSession(
		name,
		func(session *Session) bool { return session.CINudge() == prev && session.PullRequestHeadSHA == head },
		func(session *Session) { setSessionCINudge(session, next) },
		func(session *Session) { setSessionCINudge(session, prev) },
	)
}

// ReleaseCINudge puts prev back on the named session when it still holds reserved. On error the
// file still holds reserved, so the record in memory keeps it too.
func (s *State) ReleaseCINudge(name string, reserved, prev CINudge) error {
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

func setSessionCINudge(session *Session, nudge CINudge) {
	session.CINudgePullRequest = nudge.Number
	session.CINudgeAttempts = nudge.Attempts
	session.CINudgeHead = nudge.Head
}
