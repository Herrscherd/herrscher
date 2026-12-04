//go:build !unix

package vault

import (
	"io/fs"
	"os"
	"path/filepath"
)

func openKeyFile(path string) (*os.File, error) {
	return os.Open(filepath.Clean(path))
}

func keyFileOpen(fs.FileInfo) bool {
	return false
}
