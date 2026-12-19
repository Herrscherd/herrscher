package sessiondiff

import (
	"context"
	"errors"
	"strings"
)

// ErrBranchExists reports that RestoreBranch found a branch of that name already in place, and left it unchanged.
var ErrBranchExists = errors.New("branch exists")

// RestoreBranch creates the local branch name at commit only while no branch of that name exists: a branch that a commit made in the meantime recreated is never overwritten, and ErrBranchExists reports it.
func RestoreBranch(ctx context.Context, dir, name, commit string) error {
	ref := "refs/heads/" + name
	_, err := gitRaw(ctx, dir, "update-ref", ref, commit, strings.Repeat("0", len(commit)))
	if err == nil {
		return nil
	}
	if _, exists := resolveCommit(ctx, dir, ref); exists {
		return ErrBranchExists
	}
	return err
}
