package host

import (
	"context"
	"errors"
	"os/exec"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/forgeport"
	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/internal/redact"
	"github.com/Herrscherd/herrscher/core/internal/runner"
)

const (
	originRemote     = "origin"
	gitMissingKey    = 1
	gitDetachedKey   = 1
	gitUnbornKey     = 1
	prGitStderrLimit = 4 << 10
)

type prOriginError struct {
	dir   string
	cause error
}

func (e prOriginError) Error() string { return e.cause.Error() }

func (e prOriginError) Unwrap() error { return e.cause }

func prOriginRepo(ctx context.Context, dir string) (contracts.ForgeRepoRef, error) {
	raw, err := prGit(ctx, dir, nil, "config", "--get", "remote."+originRemote+".url")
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
	if exitedWith(err, gitMissingKey) {
		return errPRNoOrigin
	}
	return err
}

func branchPushed(ctx context.Context, dir, branch string, env []string) (bool, error) {
	head, err := prGit(ctx, dir, nil, "rev-parse", "--verify", "--quiet", "HEAD")
	if exitedWith(err, gitUnbornKey) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	remote, err := prGit(ctx, dir, env, "ls-remote", "--heads", originRemote, "refs/heads/"+branch)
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
	return exitedWith(err, gitDetachedKey)
}

func exitedWith(err error, code int) bool {
	var exited *exec.ExitError
	return errors.As(err, &exited) && exited.ExitCode() == code
}

func defaultBranch(ctx context.Context, dir string) (string, error) {
	ref, err := prGit(ctx, dir, nil, "symbolic-ref", "--quiet", "--short", "refs/remotes/"+originRemote+"/HEAD")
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

type gitRunner func(ctx context.Context, dir string, env []string, args ...string) (string, error)

func (p sessionPRs) refusePRRedirection(ctx context.Context, language i18n.Language, dir string) error {
	if err := gitenv.RefuseRemoteRedirection(ctx, dir, originRemote); err != nil {
		return p.failure(language, err)
	}
	return nil
}

func prGit(ctx context.Context, dir string, env []string, args ...string) (string, error) {
	cmd := runner.Local{}.Command(ctx, dir, append([]string{"git"}, args...)...)
	gitenv.Extend(cmd, env)
	stderr := &syncBuffer{limit: prGitStderrLimit}
	cmd.Stderr = stderr
	out, err := cmd.Output()
	text := strings.TrimSpace(string(out))
	if err != nil && ctx.Err() != nil {
		return "", prGitInterruptedError{args: args, cause: ctx.Err()}
	}
	if err != nil {
		return text, prGitFailedError{args: args, output: redact.Output([]byte(stderr.String())), cause: err}
	}
	return text, nil
}

type prGitFailedError struct {
	args   []string
	output string
	cause  error
}

func (e prGitFailedError) Error() string {
	command := "git " + strings.Join(e.args, " ")
	if e.output == "" {
		return command + ": " + e.cause.Error()
	}
	return command + ": " + e.output + ": " + e.cause.Error()
}

func (e prGitFailedError) Unwrap() error { return e.cause }

type prGitInterruptedError struct {
	args  []string
	cause error
}

func (e prGitInterruptedError) Error() string {
	return "git " + strings.Join(e.args, " ") + ": " + e.cause.Error()
}

func (e prGitInterruptedError) Unwrap() error { return e.cause }
