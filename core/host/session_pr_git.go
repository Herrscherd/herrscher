package host

import (
	"context"
	"errors"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/forgeport"
	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/internal/checkout"
)

const (
	originRemote   = "origin"
	gitMissingKey  = 1
	gitDetachedKey = 1
	gitUnbornKey   = 1
)

type prOriginError struct {
	dir   string
	cause error
}

func (e prOriginError) Error() string { return e.cause.Error() }

func (e prOriginError) Unwrap() error { return e.cause }

func (e prOriginError) reason() string {
	if failed, ok := errors.AsType[checkout.FailedError](e.cause); ok && failed.Output != "" {
		return failed.Output
	}
	return e.cause.Error()
}

func prOriginRepo(ctx context.Context, dir string) (contracts.ForgeRepoRef, error) {
	raw, err := checkout.Git(ctx, dir, nil, "config", "--get", "remote."+originRemote+".url")
	if err != nil {
		return contracts.ForgeRepoRef{}, prOriginError{dir: dir, cause: missingOriginCause(err)}
	}
	if raw == "" {
		return contracts.ForgeRepoRef{}, prOriginError{dir: dir, cause: errPRNoOrigin}
	}
	repo, err := contracts.ParseRepoRef(raw)
	if err != nil {
		return contracts.ForgeRepoRef{}, prOriginError{dir: dir, cause: err}
	}
	if repo.Host().String() != forgeport.DefaultHost() {
		return contracts.ForgeRepoRef{}, contracts.ErrForgeWrongHost
	}
	return repo, nil
}

func missingOriginCause(err error) error {
	if checkout.ExitedWith(err, gitMissingKey) {
		return errPRNoOrigin
	}
	return err
}

func branchPushed(ctx context.Context, dir, branch string, env []string) (bool, error) {
	head, err := checkout.Git(ctx, dir, nil, "rev-parse", "--verify", "--quiet", "HEAD")
	if checkout.ExitedWith(err, gitUnbornKey) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	remote, err := checkout.Git(ctx, dir, env, "ls-remote", "--heads", originRemote, "refs/heads/"+branch)
	if err != nil {
		return false, err
	}
	remoteHead, _, _ := strings.Cut(remote, "\t")
	return remoteHead != "" && remoteHead == head, nil
}

func (p sessionPRs) currentBranch(ctx context.Context, dir string) (string, bool, error) {
	branch, err := p.git(ctx, dir, nil, "symbolic-ref", "--quiet", "--short", "HEAD")
	if detachedHead(err) {
		return p.detachedHeadState(ctx, dir)
	}
	if err != nil {
		return "", false, err
	}
	return branch, branch == "", nil
}

func (p sessionPRs) detachedHeadState(ctx context.Context, dir string) (string, bool, error) {
	if _, err := p.git(ctx, dir, nil, "rev-parse", "--verify", "--quiet", "HEAD^{commit}"); err != nil {
		return "", false, err
	}
	return "", true, nil
}

func detachedHead(err error) bool {
	return checkout.ExitedWith(err, gitDetachedKey)
}

func defaultBranch(ctx context.Context, dir string) (string, error) {
	ref, err := checkout.Git(ctx, dir, nil, "symbolic-ref", "--quiet", "--short", "refs/remotes/"+originRemote+"/HEAD")
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return "", ctxErr
		}
		return "", errPRNoBase
	}
	if ref == "" {
		return "", errPRNoBase
	}
	return strings.TrimPrefix(ref, originRemote+"/"), nil
}

func (p sessionPRs) refusePRRedirection(ctx context.Context, language i18n.Language, dir string) error {
	if err := gitenv.RefuseRemoteRedirection(ctx, dir, originRemote); err != nil {
		return p.failure(language, err)
	}
	return nil
}
