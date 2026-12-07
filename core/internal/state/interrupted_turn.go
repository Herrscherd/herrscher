package state

// SetInterruptedTurn marks the turn sent to the backend and not yet settled, or clears the mark when turnID is empty.
func (s *State) SetInterruptedTurn(name, turnID string) error {
	return s.setSessionField(name, func(sess *Session) *string { return &sess.InterruptedTurn }, turnID)
}

// SetFinishedTurn records that the turn was completed, before its reply is written, so a restart does not announce it as interrupted.
func (s *State) SetFinishedTurn(name, turnID string) error {
	return s.setSessionField(name, func(sess *Session) *string { return &sess.FinishedTurn }, turnID)
}

// SetFinishedTurnAndResumeToken records that the turn was completed and keeps the resume token it produced, in one
// save written before the reply, so a restart neither announces the turn as interrupted nor loses its conversation.
// An empty token leaves the stored one as it is.
func (s *State) SetFinishedTurnAndResumeToken(name, turnID, token string) error {
	return s.commit(func() (func(), bool) {
		idx, ok := s.sessionIndexLocked(name)
		if !ok {
			return nil, false
		}
		sess := &s.Sessions[idx]
		previousFinished, previousToken := sess.FinishedTurn, sess.ResumeToken
		nextToken := previousToken
		if token != "" {
			nextToken = token
		}
		if sess.FinishedTurn == turnID && nextToken == previousToken {
			return nil, false
		}
		sess.FinishedTurn, sess.ResumeToken = turnID, nextToken
		return func() {
			if idx, ok := s.sessionIndexLocked(name); ok {
				restoreIfUnchanged(&s.Sessions[idx].FinishedTurn, turnID, previousFinished)
				restoreIfUnchanged(&s.Sessions[idx].ResumeToken, nextToken, previousToken)
			}
		}, true
	})
}

// ClearTurnMark drops the open mark and the finished record only where they name turnID, so a settling turn never drops another turn's mark; on a failed save both fields stay as they were.
func (s *State) ClearTurnMark(name, turnID string) error {
	return s.commit(func() (func(), bool) {
		idx, ok := s.sessionIndexLocked(name)
		if !ok {
			return nil, false
		}
		sess := &s.Sessions[idx]
		previousTurn, previousFinished := sess.InterruptedTurn, sess.FinishedTurn
		nextTurn, nextFinished := clearedIfOwnedBy(previousTurn, turnID), clearedIfOwnedBy(previousFinished, turnID)
		if nextTurn == previousTurn && nextFinished == previousFinished {
			return nil, false
		}
		sess.InterruptedTurn, sess.FinishedTurn = nextTurn, nextFinished
		return func() {
			if idx, ok := s.sessionIndexLocked(name); ok {
				restoreIfUnchanged(&s.Sessions[idx].InterruptedTurn, nextTurn, previousTurn)
				restoreIfUnchanged(&s.Sessions[idx].FinishedTurn, nextFinished, previousFinished)
			}
		}, true
	})
}

func clearedIfOwnedBy(current, turnID string) string {
	if current == turnID {
		return ""
	}
	return current
}

// SetResumeTokenAndClearInterruptedTurn stores a restored resume token and drops the mark of the previous conversation in one save; on a failed save both fields stay as they were.
func (s *State) SetResumeTokenAndClearInterruptedTurn(name, token string) error {
	return s.commit(func() (func(), bool) {
		idx, ok := s.sessionIndexLocked(name)
		if !ok {
			return nil, false
		}
		sess := &s.Sessions[idx]
		previousToken, previousTurn := sess.ResumeToken, sess.InterruptedTurn
		sess.ResumeToken = token
		sess.InterruptedTurn = ""
		return func() {
			if idx, ok := s.sessionIndexLocked(name); ok {
				restoreIfUnchanged(&s.Sessions[idx].ResumeToken, token, previousToken)
				restoreIfUnchanged(&s.Sessions[idx].InterruptedTurn, "", previousTurn)
			}
		}, true
	})
}
