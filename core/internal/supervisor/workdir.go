package supervisor

import (
	"errors"
	"io/fs"
	"os"
)

// ErrWorkdirGone marks a launch refused because the session folder no longer exists.
var ErrWorkdirGone = errors.New("the folder is gone")

// MissingDir reports the local folder of a session and whether it no longer exists.
func MissingDir(sess Session) (string, bool) {
	if sess.Host != "" || sess.Dir == "" {
		return "", false
	}
	if _, err := os.Stat(sess.Dir); errors.Is(err, fs.ErrNotExist) {
		return sess.Dir, true
	}
	return "", false
}
