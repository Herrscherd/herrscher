package atomicfile

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/Herrscherd/herrscher/internal/filelock"
)

// Update replaces path with the content change returns for it, reading and writing under one exclusive lock of path, so two updaters never lose each other's change. A missing file reads as nil. When change returns the bytes already in the file, Update writes nothing. The lock is taken across processes, so the CLI and the daemon may both update the same file.
func Update(ctx context.Context, path string, perm os.FileMode, change func(current []byte) ([]byte, error)) error {
	release, err := filelock.Acquire(ctx, lockPath(path))
	if err != nil {
		return fmt.Errorf("lock %s: %w", path, err)
	}
	defer release()
	current, err := os.ReadFile(filepath.Clean(path))
	if errors.Is(err, fs.ErrNotExist) {
		current = nil
	} else if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	next, err := change(current)
	if err != nil {
		return err
	}
	if bytes.Equal(current, next) {
		return nil
	}
	return Write(path, next, perm)
}

func lockPath(path string) string {
	return filepath.Join(filepath.Dir(path), "."+filepath.Base(path)+".lock")
}
