//go:build !unix

package vault

import (
	"io/fs"
	"os"
)

func openKeyFile(path string) (*os.File, error) {
	return os.Open(path)
}

func keyFileOpen(fs.FileInfo) bool {
	return false
}
