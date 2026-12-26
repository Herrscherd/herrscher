package state

import contracts "github.com/Herrscherd/herrscher-contracts"

// ReviewingAs reports whether a review of a pull request runs under the name and incarnation given.
func (s *State) ReviewingAs(name, incarnation string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for idx := range s.Sessions {
		if s.Sessions[idx].AgentReview.RunningBy(name, incarnation) {
			return true
		}
	}
	return false
}

// OpenPullRequestsOf counts the open pull requests of a session and of its descendants.
func (s *State) OpenPullRequestsOf(name string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	open := make(map[int]bool)
	for idx := range s.Sessions {
		session := s.Sessions[idx]
		if session.PullRequest == 0 || session.PullRequestState != contracts.PullRequestOpen {
			continue
		}
		if s.descendsFromLocked(session.Name, name) {
			open[session.PullRequest] = true
		}
	}
	return len(open)
}

func (s *State) descendsFromLocked(session, ancestor string) bool {
	for range len(s.Sessions) {
		if session == ancestor {
			return true
		}
		idx, found := s.sessionIndexLocked(session)
		if !found || s.Sessions[idx].Parent == "" {
			return false
		}
		session = s.Sessions[idx].Parent
	}
	return false
}
