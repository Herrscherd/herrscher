package state

import "slices"

// GatewayEnabled reports whether the gateway of kind is switched on: a switched-off gateway sends and receives nothing.
func (s *State) GatewayEnabled(kind string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return !slices.Contains(s.GatewaysOff, kind)
}

// ChangeGatewayEnabled switches the gateway of kind on or off and saves it; a failed save leaves the switch as it was.
func (s *State) ChangeGatewayEnabled(kind string, enabled bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	previous := s.GatewaysOff
	next := slices.DeleteFunc(slices.Clone(previous), func(off string) bool { return off == kind })
	if !enabled {
		next = append(next, kind)
	}
	s.GatewaysOff = next
	return s.saveOrRevertLocked(func() {
		s.GatewaysOff = previous
	})
}
