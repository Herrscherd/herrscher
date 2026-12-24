//go:build unix

package mcpregistry

import (
	"os"
	"path/filepath"
	"syscall"
)

func openImportFile(path string) (*os.File, error) {
	return os.OpenFile(filepath.Clean(path), os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
}
