//go:build unix

package vault

import (
	"io/fs"
	"os"
	"syscall"
)

const keyForbiddenBits fs.FileMode = 0o077

func openKeyFile(root *os.Root, name string) (*os.File, error) {
	return root.OpenFile(name, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
}

func keyFileOpen(info fs.FileInfo) bool {
	return info.Mode().Perm()&keyForbiddenBits != 0
}
