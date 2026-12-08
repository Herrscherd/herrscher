package supervisor

import (
	"errors"
	"io/fs"
	"os"

	"github.com/Herrscherd/herrscher/core/internal/state"
)

// ErrWorkdirGone marks a launch refused because the session folder no longer exists.
var ErrWorkdirGone = errors.New("the folder is gone")

// MissingDir reports the local folder of a session and whether it no longer exists.
func MissingDir(sess state.Session) (string, bool) {
	if sess.Host != "" {
		return "", false
	}
	dir := sess.Dir
	if dir == "" {
		dir = sess.Worktree
	}
	if dir == "" {
		return "", false
	}
	if _, err := os.Stat(dir); errors.Is(err, fs.ErrNotExist) {
		return dir, true
	}
	return "", false
}
