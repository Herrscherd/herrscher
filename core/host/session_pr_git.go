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

func gitOptionTakesValue(option string) bool {
	switch option {
	case "-c", "-C", "--git-dir", "--work-tree", "--namespace":
		return true
	}
	return false
}

type prOriginError struct {
	dir   string
	cause error
}

func (e prOriginError) Error() string { return e.cause.Error() }

func (e prOriginError) Unwrap() error { return e.cause }

func (e prOriginError) reason() string {
	var gitFailed prGitFailedError
	if errors.As(e.cause, &gitFailed) && gitFailed.output != "" {
		return gitFailed.output
	}
	return e.cause.Error()
}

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
	stderr := &prGitStderr{}
	cmd.Stderr = stderr
	out, err := cmd.Output()
	text := strings.TrimSpace(string(out))
	verb := prGitVerb(args)
	if err != nil && ctx.Err() != nil {
		return "", prGitInterruptedError{verb: verb, cause: ctx.Err()}
	}
	var exited *exec.ExitError
	if errors.As(err, &exited) {
		return text, prGitFailedError{verb: verb, code: exited.ExitCode(), output: prGitOutput(stderr), cause: err}
	}
	return text, err
}

func prGitVerb(args []string) string {
	for index := 0; index < len(args); index++ {
		arg := args[index]
		if gitOptionTakesValue(arg) {
			index++
			continue
		}
		if strings.HasPrefix(arg, "-") {
			continue
		}
		return arg
	}
	return ""
}

type prGitStderr struct {
	text    string
	dropped bool
}

func (s *prGitStderr) Write(data []byte) (int, error) {
	masked := redact.Mask([]byte(s.text + string(data)))
	if excess := len(masked) - prGitStderrLimit; excess > 0 {
		masked = masked[excess:]
		s.dropped = true
	}
	s.text = masked
	return len(data), nil
}

func prGitOutput(stderr *prGitStderr) string {
	output := redact.Output([]byte(stderr.text))
	if stderr.dropped {
		return strings.TrimSpace(redact.TruncatedMarker + " " + output)
	}
	return output
}

type prGitFailedError struct {
	verb   string
	code   int
	output string
	cause  error
}

func (e prGitFailedError) Error() string {
	return "git " + e.verb + ": " + e.cause.Error()
}

func (e prGitFailedError) Unwrap() error { return e.cause }

type prGitInterruptedError struct {
	verb  string
	cause error
}

func (e prGitInterruptedError) Error() string {
	return "git " + e.verb + ": " + e.cause.Error()
}

func (e prGitInterruptedError) Unwrap() error { return e.cause }
