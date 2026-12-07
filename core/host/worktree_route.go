package host

import "slices"

func IsWorktreeFacadeSub(sub string) bool {
	return slices.Contains([]string{worktreeSubCreate, worktreeSubPreExisting, worktreeSubRemove, worktreeSubMove, "materialize"}, sub)
}
