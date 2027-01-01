package state

import "slices"

// GatewayEnabled reports whether the gateway of kind is switched on: a switched-off gateway sends and receives nothing.
func (s *State) GatewayEnabled(kind string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return !slices.Contains(s.GatewaysOff, kind)
}

// ChangeGatewayEnabled switches the gateway of kind on or off and saves it; switching it back on forgets the read cursors of its salons, so they resume at the latest message. A failed save leaves the switch and the cursors as they were.
func (s *State) ChangeGatewayEnabled(kind string, enabled bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	previous := s.GatewaysOff
	previousCursors := make([][]ReadCursor, len(s.Sessions))
	for index := range s.Sessions {
		previousCursors[index] = s.Sessions[index].ReadCursors
	}
	wasOff := slices.Contains(previous, kind)
	next := slices.DeleteFunc(slices.Clone(previous), func(off string) bool { return off == kind })
	if !enabled {
		next = append(next, kind)
	}
	s.GatewaysOff = next
	if enabled && wasOff {
		for index := range s.Sessions {
			s.Sessions[index].ReadCursors = slices.DeleteFunc(slices.Clone(previousCursors[index]), func(cursor ReadCursor) bool { return cursor.Gateway == kind })
		}
	}
	return s.saveOrRevertLocked(func() {
		s.GatewaysOff = previous
		for index := range previousCursors {
			s.Sessions[index].ReadCursors = previousCursors[index]
		}
	})
}
