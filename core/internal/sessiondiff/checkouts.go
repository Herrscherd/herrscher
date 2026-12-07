package sessiondiff

import (
	"context"
	"slices"
	"strings"
)

// Toplevel returns the root directory of the worktree that contains dir.
func Toplevel(ctx context.Context, dir string) (string, error) {
	return gitOutput(ctx, dir, nil, "rev-parse", "--show-toplevel")
}

// CheckedOutBranches returns, sorted and without repetition, the branches checked out in any worktree of the repository at dir.
func CheckedOutBranches(ctx context.Context, dir string) ([]string, error) {
	out, err := gitRaw(ctx, dir, nil, "worktree", "list", "--porcelain")
	if err != nil {
		return nil, err
	}
	branches := []string{}
	for _, line := range strings.Split(out, "\n") {
		if branch, ok := strings.CutPrefix(line, "branch refs/heads/"); ok {
			branches = append(branches, branch)
		}
	}
	slices.Sort(branches)
	return slices.Compact(branches), nil
}
