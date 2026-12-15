//go:build !unix && !windows

package filelock

import (
	"io/fs"
	"os"

	"github.com/Herrscherd/herrscher/internal/localname"
)

// OpenIn opens or creates the lock file name inside root.
func OpenIn(root *os.Root, name string) (*os.File, error) {
	if err := localname.Check(name); err != nil {
		return nil, err
	}
	return root.OpenFile(name, os.O_CREATE|os.O_RDWR, lockFileMode)
}

func refusesLink(info fs.FileInfo) bool {
	return info.Mode()&fs.ModeSymlink != 0
}
