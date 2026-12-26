package worktree

import (
	"context"

	"github.com/Herrscherd/herrscher/core/internal/sessiondiff"
)

// RepositoryDefaults lists the default branches of the repository of target, which no agent may commit to or push.
func (i *Inventory) RepositoryDefaults(ctx context.Context, target Target) ([]string, error) {
	dir, err := i.locate(ctx, target)
	if err != nil {
		return nil, err
	}
	names, _, err := sessiondiff.DefaultBranches(ctx, dir, "")
	return names, err
}
