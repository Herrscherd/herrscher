package sessiondiff

import "context"

// RestoreBranch points the local branch name back at commit, for a branch DeleteBranch removed while a worktree checked it out in the gap before the delete.
func RestoreBranch(ctx context.Context, dir, name, commit string) error {
	_, err := gitRaw(ctx, dir, "update-ref", "refs/heads/"+name, commit)
	return err
}
