//go:build unix

package filelock

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestAStaleHolderOfARemovedLockFileNeverGetsTheLock(t *testing.T) {
	root := removableRoot(t)
	const name = "stale.lock"
	first, err := AcquireAndRemoveIn(context.Background(), root, name)
	if err != nil {
		t.Fatal(err)
	}
	stale, err := openIn(root, name)
	if err != nil {
		t.Fatal(err)
	}
	first()
	second, err := AcquireAndRemoveIn(context.Background(), root, name)
	if err != nil {
		t.Fatal(err)
	}
	defer second()
	release, state, err := attemptLockIn(stale, root, name)
	if release != nil {
		release()
	}
	if state == lockHeld {
		t.Fatal("a holder of a removed lock file took the lock while another holds the new one")
	}
	if err != nil {
		t.Fatalf("err = %v, want the stale file recognised", err)
	}
}

func TestTryAcquireAndRemoveInRendersAnOpenErrorInsteadOfBusy(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := root.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	if symlinkErr := os.Symlink(filepath.Join(dir, "target"), filepath.Join(dir, "link.lock")); symlinkErr != nil {
		t.Skip("symbolic links are not available:", symlinkErr)
	}
	release, held, err := TryAcquireAndRemoveIn(root, "link.lock")
	if release != nil {
		release()
	}
	if !errors.Is(err, ErrSymlink) {
		t.Fatalf("err = %v, want ErrSymlink rendered", err)
	}
	if held {
		t.Fatal("an open error was reported as a lock held by another")
	}
}
