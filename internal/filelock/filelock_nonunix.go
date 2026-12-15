//go:build !unix && !windows

package filelock

import (
	"io/fs"
	"os"
)

func openIn(root *os.Root, name string) (*os.File, error) {
	return root.OpenFile(name, os.O_CREATE|os.O_RDWR, lockFileMode)
}

func refusesLink(info fs.FileInfo) bool {
	return info.Mode()&fs.ModeSymlink != 0
}
