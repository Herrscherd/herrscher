//go:build !unix

package host

import (
	"os"
	"path/filepath"
)

func openImportFile(path string) (*os.File, error) {
	return os.Open(filepath.Clean(path))
}
