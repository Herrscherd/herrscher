package sessiondiff

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

// Unpushed counts the commits HEAD of the worktree at dir has beyond its tracked remote branch, or beyond every remote branch when it tracks none.
func Unpushed(ctx context.Context, dir string) (int, error) {
	upstream, tracked, err := probe(ctx, dir, "rev-parse", "--quiet", "--verify", "@{upstream}")
	if err != nil {
		return 0, err
	}
	args := []string{"rev-list", "--count", "HEAD", "--not", "--remotes"}
	if tracked {
		args = []string{"rev-list", "--count", upstream + "..HEAD"}
	}
	out, err := gitRaw(ctx, dir, args...)
	if err != nil {
		return 0, err
	}
	count, err := strconv.Atoi(strings.TrimSpace(out))
	if err != nil {
		return 0, fmt.Errorf("%w: unpushed commits: %w", ErrGit, err)
	}
	return count, nil
}
