package worktree

import "path/filepath"

// SessionsRoot is the directory holding the session worktrees of one instance inside repo.
func SessionsRoot(repo, instanceID string) string {
	return filepath.Join(repo, sessionsDir, instanceID)
}
