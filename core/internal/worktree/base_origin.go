package worktree

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/internal/redact"
	"github.com/Herrscherd/herrscher/core/internal/sessiondiff"
	"github.com/Herrscherd/herrscher/core/localized"
)

const originFetchLimit = 30 * time.Second

const originRemotePrefix = "origin/"

// OriginStart fetches the default branch of the repository at repo from origin, within a bounded time, and returns the
// ref a new worktree starts from: origin/<default>. A repository without an origin remote answers with an empty ref and no
// error. A fetch that fails returns the last known ref with its error, and an origin without a default branch to start
// from, or an origin/HEAD that names no branch, returns an empty ref with its error.
func OriginStart(ctx context.Context, repo string) (string, error) {
	configured, err := originConfigured(ctx, repo)
	if err != nil || !configured {
		return "", err
	}
	base, err := sessiondiff.ResolveBase(ctx, repo)
	if err != nil {
		return "", err
	}
	if !strings.HasPrefix(base, originRemotePrefix) {
		return "", errNoOriginDefault
	}
	name := strings.TrimPrefix(base, originRemotePrefix)
	fetchCtx, cancel := context.WithTimeout(ctx, originFetchLimit)
	defer cancel()
	out, fetchErr := gitenv.Command(fetchCtx, "-C", repo, "fetch", "--quiet", "origin", name).CombinedOutput()
	if fetchErr != nil {
		return base, reason(redact.Output(out), fetchErr)
	}
	return base, nil
}

var errNoOriginDefault = localized.NewSentinel(clitext.WorktreeNoOriginDefault, "worktree: origin has no default branch")

func originConfigured(ctx context.Context, repo string) (bool, error) {
	err := gitenv.Command(ctx, "-C", repo, "config", "--get", "remote.origin.url").Run()
	var exitErr *exec.ExitError
	switch {
	case err == nil:
		return true, nil
	case errors.As(err, &exitErr) && exitErr.ExitCode() == 1:
		return false, nil
	default:
		return false, err
	}
}
