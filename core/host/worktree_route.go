package host

import "slices"

// IsWorktreeFacadeSub reports whether sub is a worktree subcommand that the facade serves.
func IsWorktreeFacadeSub(sub string) bool {
	return slices.Contains([]string{worktreeSubCreate, worktreeSubPreExisting, worktreeSubRemove, worktreeSubMove, worktreeSubMaterialize}, sub)
}
