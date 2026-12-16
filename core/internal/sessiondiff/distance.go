package sessiondiff

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/Herrscherd/herrscher/core/gitenv"
)

// Distance returns how many commits HEAD of the worktree at dir has beyond base (ahead) and how many base has beyond HEAD (behind).
func Distance(ctx context.Context, dir, base string) (ahead, behind int, err error) {
	return countDistance(ctx, dir, base, "HEAD")
}

func countDistance(ctx context.Context, dir, base, head string) (ahead, behind int, err error) {
	out, err := gitRaw(ctx, dir, "rev-list", "--left-right", "--count", base+"..."+head)
	if err != nil {
		return 0, 0, err
	}
	counts := strings.Fields(out)
	if len(counts) != distanceFields {
		return 0, 0, fmt.Errorf("%w: distance from %s: %q", ErrGit, base, out)
	}
	if behind, err = strconv.Atoi(counts[0]); err != nil {
		return 0, 0, fmt.Errorf("%w: behind of %s: %w", ErrGit, base, err)
	}
	if ahead, err = strconv.Atoi(counts[1]); err != nil {
		return 0, 0, fmt.Errorf("%w: ahead of %s: %w", ErrGit, base, err)
	}
	return ahead, behind, nil
}

// HeadTime returns the committer time, in Unix seconds, of the commit HEAD points to in the worktree at dir.
func HeadTime(ctx context.Context, dir string) (int64, error) {
	out, err := gitOutput(ctx, dir, "log", "-1", "--format=%ct", "HEAD")
	if err != nil {
		return 0, err
	}
	last, err := strconv.ParseInt(out, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%w: head time: %w", ErrGit, err)
	}
	return last, nil
}

// DeleteBranch removes the local branch name from the repository at dir, and git itself refuses a branch checked out in a worktree.
func DeleteBranch(ctx context.Context, dir, name string) error {
	_, err := gitRaw(ctx, dir, "branch", "-D", gitenv.EndOfOptions, name)
	return err
}
