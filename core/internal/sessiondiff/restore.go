package sessiondiff

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// ErrBranchExists reports that RestoreBranch found a branch of that name already in place, and left it unchanged.
var ErrBranchExists = errors.New("branch exists")

// ErrBranchNotRestored reports that RestoreBranch could not create the branch and found none in place, so the branch stays absent.
var ErrBranchNotRestored = errors.New("branch not restored")

// RestoreBranch creates the local branch name at commit only while no branch of that name exists; a branch already in place is never overwritten and ErrBranchExists reports it.
func RestoreBranch(ctx context.Context, dir, name, commit string) error {
	ref := "refs/heads/" + name
	err := createBranchRef(ctx, dir, ref, commit)
	if err == nil {
		return nil
	}
	if _, exists := resolveCommit(ctx, dir, ref); exists {
		return ErrBranchExists
	}
	err = createBranchRef(ctx, dir, ref, commit)
	if err == nil {
		return nil
	}
	if _, exists := resolveCommit(ctx, dir, ref); exists {
		return ErrBranchExists
	}
	return fmt.Errorf("%w: %w", ErrBranchNotRestored, err)
}

func createBranchRef(ctx context.Context, dir, ref, commit string) error {
	_, err := gitRaw(ctx, dir, "update-ref", ref, commit, nullObjectID(commit))
	return err
}

func nullObjectID(commit string) string {
	return strings.Repeat("0", len(commit))
}
