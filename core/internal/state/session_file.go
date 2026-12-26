package state

import (
	"os"
	"path/filepath"
)

// MoveSessionFile moves a per-session file to the path its session's new name
// gives it. A missing source is not an error: a session renamed before it ever
// spoke has neither transcript nor journal to carry over.
func MoveSessionFile(oldPath, newPath string) error {
	if oldPath == "" || newPath == "" || oldPath == newPath {
		return nil
	}
	if _, err := os.Stat(oldPath); os.IsNotExist(err) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(newPath), privateDirMode); err != nil {
		return err
	}
	return os.Rename(oldPath, newPath)
}
