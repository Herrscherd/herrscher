//go:build unix

package vault

import (
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
)

const keyForbiddenBits fs.FileMode = 0o077

func openKeyFile(path string) (*os.File, error) {
	return os.OpenFile(filepath.Clean(path), os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
}

func keyFileOpen(info fs.FileInfo) bool {
	return info.Mode().Perm()&keyForbiddenBits != 0
}
