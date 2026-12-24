package sessionforge

import (
	"context"
	"errors"
	"fmt"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

var (
	// ErrRemote refuses a session whose work directory is on another machine.
	ErrRemote = errors.New("session runs on another machine")
	// ErrNoPullRequest refuses a session that records no pull request.
	ErrNoPullRequest = errors.New("session has no pull request")
	// ErrNoDir refuses a session that has no work directory.
	ErrNoDir = errors.New("session has no work directory")
	// ErrBranchUnpushed refuses a branch whose head is not at the origin.
	ErrBranchUnpushed = errors.New("branch is not pushed")
	// ErrNoBase refuses to open a pull request when the default branch of the origin is unknown.
	ErrNoBase = errors.New("origin has no known default branch")
	// ErrNoOrigin reports a work directory without an origin remote.
	ErrNoOrigin = errors.New("repository has no origin remote")
	// ErrReplyRefused refuses a reply that the review loop could not expect.
	ErrReplyRefused = errors.New("reply could not be recorded")
	// ErrOpenedUnrecorded reports a pull request that exists at the forge and that the session does not record.
	ErrOpenedUnrecorded = errors.New("pull request opened but not recorded")
	// ErrSlowForge reports a read that the forge did not answer in time.
	ErrSlowForge = errors.New("forge did not answer in time")
	// ErrCommitsUnsupported refuses to list commits at a forge that does not serve them.
	ErrCommitsUnsupported = errors.New("forge does not list the commits of a pull request")

	// ErrRepositoryRefused refuses a repository that the connection does not cover.
	ErrRepositoryRefused = errors.New("connection does not cover the repository")

	errReplyLoginUnknown = errors.New("forge connection has no login")
)

// UnknownSessionError reports a name that no session has.
type UnknownSessionError struct {
	Session string
}

func (e *UnknownSessionError) Error() string {
	return fmt.Sprintf("unknown session %q", e.Session)
}

// Facts are what a refusal can tell about its subject. Only those that matter to its cause are set.
type Facts struct {
	Session  string
	Number   int
	Head     string
	Live     string
	Reviewed string
	Branch   string
	Path     string
	Line     int
	Value    string
	URL      string
	State    contracts.PullRequestState
	Repo     string
}

// RefusalError is an error with the facts needed to explain it. Detail is what made the cause happen, when it is worth telling.
type RefusalError struct {
	Facts

	Cause  error
	Detail error
}

func (r *RefusalError) Error() string {
	if r.Detail == nil {
		return r.Cause.Error()
	}
	return r.Cause.Error() + ": " + r.Detail.Error()
}

func (r *RefusalError) Unwrap() []error {
	if r.Detail == nil {
		return []error{r.Cause}
	}
	return []error{r.Cause, r.Detail}
}

func refuse(cause error, facts Facts) error {
	return &RefusalError{Cause: cause, Facts: facts}
}

func refuseAfter(detail, cause error, facts Facts) error {
	return &RefusalError{Cause: cause, Detail: detail, Facts: facts}
}

func slowForge(ctx context.Context, err error) error {
	if err == nil || !errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return err
	}
	return fmt.Errorf("%w: %w", ErrSlowForge, err)
}
