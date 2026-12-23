package state

import "fmt"

// RunDir is the folder a session's bridge starts in: its run directory, or its worktree when no run directory is set.
func (s Session) RunDir() string {
	if s.Dir != "" {
		return s.Dir
	}
	return s.Worktree
}

// RemoteDir is the worktree of a session on its host: the directory the account and move steps address there.
func (s Session) RemoteDir() string {
	return s.Worktree
}

// SetMovedSession records a move to another host and worktree in one save, and the run directory follows the worktree.
func (s *State) SetMovedSession(name, host, worktree, resumeToken string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for idx := range s.Sessions {
		if s.Sessions[idx].Name != name {
			continue
		}
		previous := s.Sessions[idx]
		next := previous
		next.Host, next.Worktree, next.Dir, next.ResumeToken = host, worktree, worktree, resumeToken
		s.Sessions[idx] = next
		if err := s.saveLocked(); err != nil {
			s.Sessions[idx] = previous
			return fmt.Errorf("record the move of %q: %w", name, err)
		}
		return nil
	}
	return nil
}
