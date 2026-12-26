package state

import contracts "github.com/Herrscherd/herrscher-contracts"

type reviewerRun struct {
	name        string
	incarnation string
}

type openPullRequest struct {
	project string
	number  int
}

// SessionRoles is the review and pull request picture of every session, read in one pass.
type SessionRoles struct {
	reviewers map[reviewerRun]bool
	open      map[string]map[openPullRequest]bool
}

// ReadSessionRoles reads the review and pull request picture of every session under one lock.
func (s *State) ReadSessionRoles() SessionRoles {
	s.mu.Lock()
	defer s.mu.Unlock()
	roles := SessionRoles{reviewers: make(map[reviewerRun]bool), open: make(map[string]map[openPullRequest]bool)}
	for idx := range s.Sessions {
		session := s.Sessions[idx]
		if session.AgentReview.Running() {
			roles.reviewers[reviewerRun{name: session.AgentReview.Session, incarnation: session.AgentReview.Incarnation}] = true
		}
		if session.PullRequest != 0 && session.PullRequestState == contracts.PullRequestOpen {
			s.markOpenLocked(roles.open, session.Name, openPullRequest{project: session.Project, number: session.PullRequest})
		}
	}
	return roles
}

func (s *State) markOpenLocked(open map[string]map[openPullRequest]bool, name string, pullRequest openPullRequest) {
	for range len(s.Sessions) {
		if open[name] == nil {
			open[name] = make(map[openPullRequest]bool)
		}
		open[name][pullRequest] = true
		idx, found := s.sessionIndexLocked(name)
		if !found || s.Sessions[idx].Parent == "" {
			return
		}
		name = s.Sessions[idx].Parent
	}
}

// Reviewing reports whether a review of a pull request runs under the name and incarnation given.
func (r SessionRoles) Reviewing(name, incarnation string) bool {
	return r.reviewers[reviewerRun{name: name, incarnation: incarnation}]
}

// OpenPullRequests counts the open pull requests of a session and of its descendants.
func (r SessionRoles) OpenPullRequests(name string) int {
	return len(r.open[name])
}
