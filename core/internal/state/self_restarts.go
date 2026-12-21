package state

import (
	"maps"
	"slices"
	"time"
)

// LastSelfRestart is when session last restarted the daemon, and whether it ever did.
func (s *State) LastSelfRestart(session string) (time.Time, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	at, ok := s.SelfRestarts[session]
	return at, ok
}

// RecordSelfRestart notes that session restarts the daemon at when, that its turn resumes once the daemon is back, and forgets the restarts older than forgetBefore.
func (s *State) RecordSelfRestart(session string, when, forgetBefore time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	previousRestarts := maps.Clone(s.SelfRestarts)
	previousResumes := slices.Clone(s.RestartResumes)
	if s.SelfRestarts == nil {
		s.SelfRestarts = make(map[string]time.Time)
	}
	maps.DeleteFunc(s.SelfRestarts, func(_ string, at time.Time) bool { return at.Before(forgetBefore) })
	s.SelfRestarts[session] = when
	if !slices.Contains(s.RestartResumes, session) {
		s.RestartResumes = append(s.RestartResumes, session)
	}
	return s.saveOrRevertLocked(func() {
		s.SelfRestarts = previousRestarts
		s.RestartResumes = previousResumes
	})
}

// KeepRestartResumes puts back the sessions whose resume did not happen in this run, so the next start resumes them.
func (s *State) KeepRestartResumes(sessions []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	kept := slices.Clone(s.RestartResumes)
	for _, session := range sessions {
		if !slices.Contains(kept, session) {
			kept = append(kept, session)
		}
	}
	return setAndSaveLocked[[]string](s, &s.RestartResumes, kept)
}

// ForgetRestartResume drops session from the sessions to resume, when the restart it asked for did not happen.
func (s *State) ForgetRestartResume(session string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	kept := slices.DeleteFunc(slices.Clone(s.RestartResumes), func(name string) bool { return name == session })
	if len(kept) == len(s.RestartResumes) {
		return nil
	}
	return setAndSaveLocked(s, &s.RestartResumes, kept)
}

// TakeRestartResumes returns the sessions waiting to be told the daemon is back, and forgets them.
func (s *State) TakeRestartResumes() ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	taken := s.RestartResumes
	if len(taken) == 0 {
		return nil, nil
	}
	if err := setAndSaveLocked[[]string](s, &s.RestartResumes, nil); err != nil {
		return nil, err
	}
	return taken, nil
}
