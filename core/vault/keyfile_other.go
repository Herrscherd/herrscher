//go:build !unix

package vault

import (
	"io/fs"
	"os"
)

func openKeyFile(root *os.Root, name string) (*os.File, error) {
	return root.Open(name)
}

func keyFileOpen(fs.FileInfo) bool {
	return false
}
