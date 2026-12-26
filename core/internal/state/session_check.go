package state

import "github.com/Herrscherd/herrscher/core/internal/localreview"

// SetCheckRun keeps the check of the session name in memory; it is never written to the state file.
func (s *State) SetCheckRun(name string, run localreview.Check) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.checks == nil {
		s.checks = make(map[string]localreview.Check)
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
func (s *State) CheckRunOf(name string) (localreview.Check, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	run, ok := s.checks[name]
	return run, ok
}
