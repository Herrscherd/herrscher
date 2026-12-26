package state

// CheckRun is the check a session last ran, as the daemon observed it: the command that launched it and its state.
type CheckRun struct {
	Command string
	State   string
}

// SetCheckRun keeps the check of the session name in memory; it is never written to the state file.
func (s *State) SetCheckRun(name string, run CheckRun) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.checks == nil {
		s.checks = make(map[string]CheckRun)
	}
	s.checks[name] = run
}

// ClearCheckRun forgets the check of the session name.
func (s *State) ClearCheckRun(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.checks, name)
}

// CheckRunOf returns the check the session name last ran, false when none is known.
func (s *State) CheckRunOf(name string) (CheckRun, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	run, ok := s.checks[name]
	return run, ok
}
