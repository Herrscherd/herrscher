package sessiondiff

import (
	"context"
	"errors"
	"strings"
)

const (
	defaultBranchMain   = "main"
	defaultBranchMaster = "master"
	originPrefix        = "origin/"
)

// DefaultBranches lists the branches that count as the default of the repository at dir: main, master, the base a session
// starts from when it is not empty, and the default of origin. stale reports an origin/HEAD that names a branch which no
// longer exists.
func DefaultBranches(ctx context.Context, dir, base string) (names []string, stale bool, err error) {
	names = []string{defaultBranchMain, defaultBranchMaster}
	if trimmed := strings.TrimPrefix(base, originPrefix); trimmed != "" {
		names = append(names, trimmed)
	}
	resolved, err := ResolveBase(ctx, dir)
	switch {
	case errors.Is(err, ErrNoBase):
		return names, false, nil
	case errors.Is(err, ErrStaleBase):
		return names, true, nil
	case err != nil:
		return nil, false, err
	}
	return append(names, strings.TrimPrefix(resolved, originPrefix)), false, nil
}
