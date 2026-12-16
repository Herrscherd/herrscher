package atomicfile

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/internal/filelock"
)

func TestUpdateInLocksThroughTheRootNotThePath(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a directory swapped for a symbolic link is not portable to windows")
	}
	base := t.TempDir()
	dir := filepath.Join(base, "state")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := root.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})

	const name = "defaults.json"
	held, err := filelock.AcquireIn(t.Context(), root, "."+name+".lock")
	if err != nil {
		t.Fatal(err)
	}
	defer held()

	moved := filepath.Join(base, "moved")
	elsewhere := filepath.Join(base, "elsewhere")
	if err = os.Rename(dir, moved); err != nil {
		t.Fatal(err)
	}
	if err = os.Mkdir(elsewhere, 0o700); err != nil {
		t.Fatal(err)
	}
	if err = os.Symlink(elsewhere, dir); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()
	err = UpdateIn(ctx, root, name, 0o600, func([]byte) ([]byte, error) {
		return []byte("changed\n"), nil
	})
	if err == nil {
		t.Fatal("UpdateIn took the lock of a holder that keeps it, because a symbolic link redirected the lock path")
	}
	if _, statErr := os.Stat(filepath.Join(moved, name)); !errors.Is(statErr, fs.ErrNotExist) {
		t.Fatalf("the update wrote a file while another holder kept its lock: %v", statErr)
	}
}
