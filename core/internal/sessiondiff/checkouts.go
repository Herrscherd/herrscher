package sessiondiff

import (
	"context"
	"slices"
	"strings"
)

const (
	porcelainWorktree = "worktree "
	porcelainBranch   = "branch refs/heads/"
)

// Toplevel returns the root directory of the worktree that contains dir.
func Toplevel(ctx context.Context, dir string) (string, error) {
	return gitOutput(ctx, dir, "rev-parse", "--show-toplevel")
}

// CommonDir returns the absolute git directory shared by every worktree of the repository at dir.
func CommonDir(ctx context.Context, dir string) (string, error) {
	return gitOutput(ctx, dir, "rev-parse", "--path-format=absolute", "--git-common-dir")
}

// Worktree is one worktree of a repository: its path, and the branch it has checked out, empty when it is detached.
type Worktree struct {
	Path   string
	Branch string
}

// Worktrees lists every worktree of the repository at dir, read with one git call, in the order git reports them.
func Worktrees(ctx context.Context, dir string) ([]Worktree, error) {
	out, err := gitRaw(ctx, dir, "worktree", "list", "--porcelain")
	if err != nil {
		return nil, err
	}
	var worktrees []Worktree
	for _, line := range strings.Split(out, "\n") {
		if path, ok := strings.CutPrefix(line, porcelainWorktree); ok {
			worktrees = append(worktrees, Worktree{Path: path})
			continue
		}
		if branch, ok := strings.CutPrefix(line, porcelainBranch); ok && len(worktrees) > 0 {
			worktrees[len(worktrees)-1].Branch = branch
		}
	}
	return worktrees, nil
}

// CheckedOutBranches returns, sorted and without repetition, the branches checked out in any worktree of the repository at dir.
func CheckedOutBranches(ctx context.Context, dir string) ([]string, error) {
	worktrees, err := Worktrees(ctx, dir)
	if err != nil {
		return nil, err
	}
	return CheckedOut(worktrees), nil
}

// CheckedOut returns, sorted and without repetition, the branches checked out in the given worktrees.
func CheckedOut(worktrees []Worktree) []string {
	branches := []string{}
	for _, worktree := range worktrees {
		if worktree.Branch != "" {
			branches = append(branches, worktree.Branch)
		}
	}
	slices.Sort(branches)
	return slices.Compact(branches)
}
