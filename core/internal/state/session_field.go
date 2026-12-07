package state

func (s *State) setSessionField(name string, field func(*Session) *string, value string) error {
	return s.commit(func() (func(), bool) {
		idx, ok := s.sessionIndexLocked(name)
		if !ok {
			return nil, false
		}
		current := field(&s.Sessions[idx])
		if *current == value {
			return nil, false
		}
		previous := *current
		*current = value
		return func() {
			idx, ok := s.sessionIndexLocked(name)
			if ok {
				restoreIfUnchanged(field(&s.Sessions[idx]), value, previous)
			}
		}, true
	})
}

func restoreIfUnchanged(current *string, written, previous string) {
	if *current == written {
		*current = previous
	}
}
