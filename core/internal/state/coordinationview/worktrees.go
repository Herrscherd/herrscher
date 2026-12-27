package coordinationview

import (
	"context"

	"github.com/Herrscherd/herrscher/core/internal/session/coordination"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
)

// Worktrees reads and merges the branches of the sessions.
type Worktrees struct {
	Worktreer *worktree.Worktreer
}

// IsClean reports whether nothing is left to commit at path.
func (w Worktrees) IsClean(ctx context.Context, path string) (bool, error) {
	return w.Worktreer.IsCleanAt(ctx, path)
}

// Branch returns the branch a session starts on.
func (w Worktrees) Branch(session string) string {
	return w.Worktreer.Branch(session)
}

// BranchExists reports whether the repository at path holds branch.
func (w Worktrees) BranchExists(ctx context.Context, path, branch string) (bool, error) {
	return w.Worktreer.BranchExistsAt(ctx, path, branch)
}

// SessionBranch returns the session branch checked out at path.
func (w Worktrees) SessionBranch(ctx context.Context, path string) (string, error) {
	return worktree.SessionBranch(ctx, w.Worktreer, path)
}

// Merge merges branch into what is checked out at leadPath.
func (w Worktrees) Merge(ctx context.Context, leadPath, branch string) (coordination.Merge, error) {
	outcome, conflicts, err := w.Worktreer.MergeInto(ctx, leadPath, branch)
	if err != nil {
		return coordination.Merge{}, err
	}
	switch outcome {
	case worktree.MergeConflict:
		return coordination.Merge{Outcome: coordination.MergeConflict, Conflicts: conflicts}, nil
	case worktree.MergeUpToDate:
		return coordination.Merge{Outcome: coordination.MergeUpToDate}, nil
	case worktree.MergeApplied:
	}
	return coordination.Merge{Outcome: coordination.MergeApplied}, nil
}
