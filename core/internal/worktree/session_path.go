package worktree

import "path/filepath"

// OwnsSessionPath reports whether path is a session worktree that instanceID recorded under repo: the only
// worktrees a session move may read or replace on a machine.
func OwnsSessionPath(repo, instanceID, path string) bool {
	_, ok := recordedChild(filepath.Join(repo, sessionsDir, instanceID), path)
	return ok
}
