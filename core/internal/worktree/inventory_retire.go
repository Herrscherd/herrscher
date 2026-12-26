package worktree

import (
	"context"
	"strings"

	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/internal/sessiondiff"
)

// RetireMerged deletes the worktree at path and then its local branch, once the branch is merged in the default branch
// of the repository target names and checked out at path only. Every commit of a merged branch is then on the default
// branch of origin, so no commit is left unpushed. A dirty worktree, a worktree held by a session or a branch checked out
// elsewhere is kept.
func (i *Inventory) RetireMerged(ctx context.Context, target Target, path, branch string) error {
	dir, err := i.locate(ctx, target)
	if err != nil {
		return err
	}
	base, err := resolveBase(ctx, dir, target.Project)
	if err != nil {
		return err
	}
	if strings.TrimPrefix(base, "origin/") == branch {
		return refuse(RefusedForbidden, branch)
	}
	measured, found, err := sessiondiff.BranchDistance(ctx, dir, base, branch)
	if err != nil {
		return err
	}
	if !found || !measured.IsMerged() {
		return refuse(RefusedNotMerged, branch)
	}
	if err := requireOnlyAt(ctx, path, branch); err != nil {
		return err
	}
	if err := i.DeleteWorktree(ctx, path, false); err != nil {
		return err
	}
	return sessiondiff.DeleteBranch(ctx, dir, branch, measured.Commit)
}

func requireOnlyAt(ctx context.Context, path, branch string) error {
	head, err := gitenv.Command(ctx, "-C", path, "symbolic-ref", "--short", "HEAD").Output()
	if err != nil {
		return refuse(RefusedWorktreePath, path)
	}
	if strings.TrimSpace(string(head)) != branch {
		return refuse(RefusedCheckedOut, branch)
	}
	return nil
}
