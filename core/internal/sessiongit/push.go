package sessiongit

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/internal/checkout"
	"github.com/Herrscherd/herrscher/core/internal/sessiondiff"
)

const (
	rejectedMarker   = "[rejected]"
	missingConfigKey = 1
)

var (
	// ErrPushBase reports a push of the branch the session started from, or of a default branch.
	ErrPushBase = errors.New("the base branch is not pushed")
	// ErrPushForbidden reports a push of a branch the rules of the project protect.
	ErrPushForbidden = errors.New("the rules of the project forbid pushing this branch")
	// ErrPushNoOrigin reports a repository without an origin remote.
	ErrPushNoOrigin = errors.New("the repository has no origin remote")
	// ErrPushRejected reports a remote branch that holds commits the checkout does not have.
	ErrPushRejected = errors.New("the remote branch has other commits")
	// ErrPushRedirected reports an origin whose address the configuration of the repository changes.
	ErrPushRedirected = errors.New("the configuration of the repository redirects its origin")
	// ErrPushFailed reports a push git could not do.
	ErrPushFailed = errors.New("the push failed")
)

// Pushed is what a push sent. StaleOriginHead tells that the default branch the clone knows is no longer on the remote.
type Pushed struct {
	Branch          string
	Upstream        string
	Commits         int
	StaleOriginHead bool
}

// Push sends the branch of session to its origin and never forces it. The remote has limit to answer.
func Push(ctx context.Context, session Session, limit time.Duration) (Pushed, error) {
	if err := session.Present(); err != nil {
		return Pushed{}, err
	}
	branch, err := session.branch(ctx)
	if err != nil {
		return Pushed{}, err
	}
	base, staleOriginHead, err := pushBase(ctx, session, branch)
	if err != nil {
		return Pushed{}, err
	}
	if originErr := requireOrigin(ctx, session.Dir); originErr != nil {
		return Pushed{}, originErr
	}
	remoteCtx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	if redirected := refuseRedirectedOrigin(remoteCtx, session.Dir); redirected != nil {
		return Pushed{}, redirected
	}
	remoteHead, err := remoteBranchHead(remoteCtx, session.Dir, branch)
	if err != nil {
		return Pushed{}, err
	}
	commits, err := commitsToPush(ctx, session.Dir, base, remoteHead)
	if err != nil {
		return Pushed{}, err
	}
	if sendErr := send(remoteCtx, session.Dir, branch); sendErr != nil {
		return Pushed{}, sendErr
	}
	return Pushed{Branch: branch, Upstream: onOrigin(branch), Commits: commits, StaleOriginHead: staleOriginHead}, nil
}

func pushBase(ctx context.Context, session Session, branch string) (string, bool, error) {
	base, baseErr := session.base(ctx)
	defaults, staleOriginHead, err := sessiondiff.DefaultBranches(ctx, session.Dir, base)
	if err != nil {
		return "", false, err
	}
	if slices.Contains(defaults, branch) {
		return "", false, ErrPushBase
	}
	if session.Rules.Forbids(branch) {
		return "", false, ErrPushForbidden
	}
	return base, staleOriginHead, baseErr
}

func send(ctx context.Context, dir, branch string) error {
	out, err := checkout.Git(ctx, dir, []string{gitenv.NonInteractive}, "push", "--porcelain", "--set-upstream", checkout.OriginRemote, "HEAD:refs/heads/"+branch)
	if err == nil {
		return nil
	}
	if strings.Contains(out, rejectedMarker) {
		return ErrPushRejected
	}
	return failure(ErrPushFailed, err)
}

func requireOrigin(ctx context.Context, dir string) error {
	url, err := checkout.Git(ctx, dir, nil, "config", "--get", "remote."+checkout.OriginRemote+".url")
	if err != nil {
		if checkout.ExitedWith(err, missingConfigKey) {
			return ErrPushNoOrigin
		}
		return failure(ErrPushFailed, err)
	}
	if url == "" {
		return ErrPushNoOrigin
	}
	return nil
}

func refuseRedirectedOrigin(ctx context.Context, dir string) error {
	err := gitenv.RefuseRemoteRedirection(ctx, dir, checkout.OriginRemote)
	if err == nil {
		return nil
	}
	if _, redirected := errors.AsType[gitenv.RemoteRedirectionError](err); redirected {
		return ErrPushRedirected
	}
	return failure(ErrPushFailed, err)
}

func remoteBranchHead(ctx context.Context, dir, branch string) (string, error) {
	out, err := checkout.Git(ctx, dir, []string{gitenv.NonInteractive}, "ls-remote", "--heads", checkout.OriginRemote, "refs/heads/"+branch)
	if err != nil {
		return "", failure(ErrPushFailed, err)
	}
	head, _, _ := strings.Cut(out, "\t")
	return head, nil
}

func commitsToPush(ctx context.Context, dir, base, remoteHead string) (int, error) {
	if remoteHead == "" {
		return countCommits(ctx, dir, base+"..HEAD")
	}
	if !hasCommit(ctx, dir, remoteHead) {
		return 0, ErrPushRejected
	}
	return countCommits(ctx, dir, remoteHead+"..HEAD")
}

func hasCommit(ctx context.Context, dir, sha string) bool {
	_, err := checkout.Git(ctx, dir, nil, "cat-file", "-e", sha+"^{commit}")
	return err == nil
}
