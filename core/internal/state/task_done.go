package state

// SetTaskDone persists whether the session has delivered its report for the turn it is on.
func (s *State) SetTaskDone(name string, done bool) error {
	return s.commit(func() (func(), bool) {
		idx, ok := s.sessionIndexLocked(name)
		if !ok {
			return nil, false
		}
		sess := &s.Sessions[idx]
		previous := sess.TaskDone
		if previous == done {
			return nil, false
		}
		sess.TaskDone = done
		return func() {
			if idx, ok := s.sessionIndexLocked(name); ok && s.Sessions[idx].TaskDone == done {
				s.Sessions[idx].TaskDone = previous
			}
		}, true
	})
}
