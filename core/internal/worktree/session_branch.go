package worktree

import (
	"context"
	"path/filepath"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/gitref"
)

const branchReadTimeout = 2 * time.Second

// SessionsBranchBudget bounds the branch reads of one listing of sessions, so a
// stuck worktree cannot hold a whole listing for as long as it takes each of
// its reads to give up.
const SessionsBranchBudget = 5 * time.Second

// BranchReader reads which branch a session worktree has checked out.
type BranchReader interface {
	Branch(name string) string
	BranchAt(ctx context.Context, path string) (string, error)
}

// SessionBranch returns the branch checked out in the session worktree
// recorded at path. A renamed session keeps the worktree and branch it was
// created with, so when the worktree cannot be read the branch is named after
// the recorded directory, never after the session's current name, and the
// read error comes back beside it.
func SessionBranch(ctx context.Context, worktrees BranchReader, path string) (string, error) {
	branch, err := worktrees.BranchAt(ctx, path)
	if err != nil || branch == "" {
		return worktrees.Branch(filepath.Base(path)), err
	}
	if err := gitref.CheckBranch(branch); err != nil {
		return "", err
	}
	return branch, nil
}

// CheckedOutBranch returns the branch checked out in the worktree at path, or an empty name when it cannot be read or does not answer in time.
func CheckedOutBranch(ctx context.Context, branches BranchReader, path string) string {
	if path == "" {
		return ""
	}
	ctx, cancel := context.WithTimeout(ctx, branchReadTimeout)
	defer cancel()
	branch, err := branches.BranchAt(ctx, path)
	if err != nil {
		return ""
	}
	return branch
}
