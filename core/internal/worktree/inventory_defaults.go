package worktree

import (
	"context"
	"errors"
	"strings"

	"github.com/Herrscherd/herrscher/core/internal/sessiondiff"
)

func (i *Inventory) RepositoryDefaults(ctx context.Context, target Target) ([]string, error) {
	dir, err := i.locate(ctx, target)
	if err != nil {
		return nil, err
	}
	return defaultBranchNames(ctx, dir)
}

func defaultBranchNames(ctx context.Context, dir string) ([]string, error) {
	names := []string{"main", "master"}
	resolved, err := sessiondiff.ResolveBase(ctx, dir)
	switch {
	case errors.Is(err, sessiondiff.ErrNoBase), errors.Is(err, sessiondiff.ErrStaleBase):
		return names, nil
	case err != nil:
		return nil, err
	}
	return append(names, strings.TrimPrefix(resolved, "origin/")), nil
}
