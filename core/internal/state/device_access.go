package state

// DeviceAccessEnabled reports whether the daemon opens its device doors: a daemon whose operator switched them off accepts no device until they are switched on again.
func (s *State) DeviceAccessEnabled() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return !s.DevicesOff
}

// ChangeDeviceAccess switches the device doors on or off and saves it. A failed save leaves the switch as it was.
func (s *State) ChangeDeviceAccess(enabled bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	previous := s.DevicesOff
	s.DevicesOff = !enabled
	return s.saveOrRevertLocked(func() {
		s.DevicesOff = previous
	})
}
