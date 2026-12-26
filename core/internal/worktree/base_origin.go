package worktree

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/internal/redact"
	"github.com/Herrscherd/herrscher/core/internal/sessiondiff"
)

const originFetchLimit = 30 * time.Second

const originRemotePrefix = "origin/"

// OriginStart fetches the default branch of the repository at repo from origin, within a bounded time, and returns the
// ref a new worktree starts from: origin/<default>. A fetch that fails returns the last known ref with its error, and an
// empty ref without error when the repository has no default branch or no origin ref to start from.
func OriginStart(ctx context.Context, repo string) (string, error) {
	base, err := sessiondiff.ResolveBase(ctx, repo)
	if err != nil || !strings.HasPrefix(base, originRemotePrefix) {
		return "", nil
	}
	name := strings.TrimPrefix(base, originRemotePrefix)
	fetchCtx, cancel := context.WithTimeout(ctx, originFetchLimit)
	defer cancel()
	out, fetchErr := gitenv.Command(fetchCtx, "-C", repo, "fetch", "--quiet", "origin", name).CombinedOutput()
	if fetchErr != nil {
		return base, fmt.Errorf("fetch of origin %s failed: %w: %s", name, fetchErr, redact.Output(out))
	}
	return base, nil
}
