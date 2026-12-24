package sessionforge

import (
	"context"
	"errors"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/forgeport"
	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/internal/checkout"
)

const (
	gitMissingKey  = 1
	gitDetachedKey = 1
	gitUnbornKey   = 1
)

// OriginError reports a work directory whose origin repository cannot be told.
type OriginError struct {
	Dir   string
	Cause error
}

func (e *OriginError) Error() string { return e.Cause.Error() }

func (e *OriginError) Unwrap() error { return e.Cause }

// Reason returns what git printed when it failed, or else the cause itself.
func (e *OriginError) Reason() string {
	if failed, ok := errors.AsType[checkout.FailedError](e.Cause); ok && failed.Output != "" {
		return failed.Output
	}
	return e.Cause.Error()
}

type workTree struct {
	git checkout.Runner
	dir string
}

func (w workTree) origin(ctx context.Context) (contracts.ForgeRepoRef, error) {
	raw, err := w.git(ctx, w.dir, nil, "config", "--get", "remote."+checkout.OriginRemote+".url")
	if err != nil {
		return contracts.ForgeRepoRef{}, &OriginError{Dir: w.dir, Cause: missingOriginCause(err)}
	}
	if raw == "" {
		return contracts.ForgeRepoRef{}, &OriginError{Dir: w.dir, Cause: ErrNoOrigin}
	}
	repo, err := contracts.ParseRepoRef(raw)
	if err != nil {
		return contracts.ForgeRepoRef{}, &OriginError{Dir: w.dir, Cause: err}
	}
	if repo.Host().String() != forgeport.DefaultHost() {
		return contracts.ForgeRepoRef{}, contracts.ErrForgeWrongHost
	}
	return repo, nil
}

func missingOriginCause(err error) error {
	if checkout.ExitedWith(err, gitMissingKey) {
		return ErrNoOrigin
	}
	return err
}

func (w workTree) verifiedOrigin(ctx context.Context) (contracts.ForgeRepoRef, error) {
	repo, err := w.origin(ctx)
	if err != nil {
		return contracts.ForgeRepoRef{}, err
	}
	if err := gitenv.RefuseRemoteRedirection(ctx, w.dir, checkout.OriginRemote); err != nil {
		return contracts.ForgeRepoRef{}, err
	}
	return repo, nil
}

func (w workTree) pushed(ctx context.Context, branch string, env []string) (bool, error) {
	head, err := w.git(ctx, w.dir, nil, "rev-parse", "--verify", "--quiet", "HEAD")
	if checkout.ExitedWith(err, gitUnbornKey) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	remote, err := w.git(ctx, w.dir, env, "ls-remote", "--heads", checkout.OriginRemote, "refs/heads/"+branch)
	if err != nil {
		return false, err
	}
	remoteHead, _, _ := strings.Cut(remote, "\t")
	return remoteHead != "" && remoteHead == head, nil
}

func (w workTree) branch(ctx context.Context) (string, bool, error) {
	branch, err := w.git(ctx, w.dir, nil, "symbolic-ref", "--quiet", "--short", "HEAD")
	if checkout.ExitedWith(err, gitDetachedKey) {
		return "", true, w.committed(ctx)
	}
	if err != nil {
		return "", false, err
	}
	return branch, branch == "", nil
}

func (w workTree) committed(ctx context.Context) error {
	_, err := w.git(ctx, w.dir, nil, "rev-parse", "--verify", "--quiet", "HEAD^{commit}")
	return err
}

func (w workTree) defaultBranch(ctx context.Context) (string, error) {
	ref, err := w.git(ctx, w.dir, nil, "symbolic-ref", "--quiet", "--short", "refs/remotes/"+checkout.OriginRemote+"/HEAD")
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return "", ctxErr
		}
		return "", ErrNoBase
	}
	if ref == "" {
		return "", ErrNoBase
	}
	return strings.TrimPrefix(ref, checkout.OriginRemote+"/"), nil
}
