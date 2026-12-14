package state

// RoleMappingTable returns a copy of the group-to-role table.
func (s *State) RoleMappingTable() map[string]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return cloneStrings(s.RoleMappings)
}

// SetRoleMapping gives every unlinked identity carrying group the role, and persists.
func (s *State) SetRoleMapping(group, role string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	previous := cloneStrings(s.RoleMappings)
	if s.RoleMappings == nil {
		s.RoleMappings = make(map[string]string)
	}
	s.RoleMappings[group] = role
	return s.saveOrRevertLocked(func() { s.RoleMappings = previous })
}

// RemoveRoleMapping drops the mapping of group, reporting whether it was there.
func (s *State) RemoveRoleMapping(group string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.RoleMappings[group]; !ok {
		return false, nil
	}
	previous := cloneStrings(s.RoleMappings)
	delete(s.RoleMappings, group)
	if len(s.RoleMappings) == 0 {
		s.RoleMappings = nil
	}
	return true, s.saveOrRevertLocked(func() { s.RoleMappings = previous })
}

func cloneStrings(table map[string]string) map[string]string {
	out := make(map[string]string, len(table))
	for k, v := range table {
		out[k] = v
	}
	return out
}
