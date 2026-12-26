package roster

import contracts "github.com/Herrscherd/herrscher-contracts"

// Entry is what a listing for a person shows of a recorded session.
type Entry struct {
	Name        string
	Type        string
	Channel     string
	PullRequest PullRequest
}

// PullRequest is the pull request a session works on, with a zero Number when it has none.
type PullRequest struct {
	Number int
	State  contracts.PullRequestState
	Draft  bool
}
