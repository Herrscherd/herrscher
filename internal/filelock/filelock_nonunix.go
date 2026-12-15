//go:build !unix && !windows

package filelock

import (
	"os"
)

// OpenIn opens or creates the lock file name inside root.
func OpenIn(root *os.Root, name string) (*os.File, error) {
	return root.OpenFile(name, os.O_CREATE|os.O_RDWR, lockFileMode)
}
