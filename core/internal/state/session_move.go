package state

import "fmt"

// SetMovedSession points the named session at another host and worktree and sets its resume token in one save, so a
// move is either wholly recorded or not at all. A missing session is a no-op, as in the other setters.
func (s *State) SetMovedSession(name, host, worktree, resumeToken string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for idx := range s.Sessions {
		if s.Sessions[idx].Name != name {
			continue
		}
		previous := s.Sessions[idx]
		next := previous
		next.Host, next.Worktree, next.ResumeToken = host, worktree, resumeToken
		s.Sessions[idx] = next
		if err := s.saveLocked(); err != nil {
			s.Sessions[idx] = previous
			return fmt.Errorf("record the move of %q: %w", name, err)
		}
		return nil
	}
	return nil
}
