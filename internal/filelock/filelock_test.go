//go:build unix || windows

package filelock

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestAcquireHoldsOffASecondAcquireUntilRelease(t *testing.T) {
	_, root := lockDirRoot(t)
	release, err := AcquireIn(t.Context(), root, ".lock")
	if err != nil {
		t.Fatalf("first AcquireIn: %v", err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	if _, err = AcquireIn(ctx, root, ".lock"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("second AcquireIn while held = %v, want the context error", err)
	}

	release()
	again, err := AcquireIn(t.Context(), root, ".lock")
	if err != nil {
		t.Fatalf("AcquireIn after release: %v", err)
	}
	again()
}

func TestAcquireCreatesTheLockFileOwnerOnly(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("file modes carry no owner-only meaning on windows")
	}
	dir, root := lockDirRoot(t)
	release, err := AcquireIn(t.Context(), root, ".lock")
	if err != nil {
		t.Fatalf("AcquireIn: %v", err)
	}
	defer release()
	info, err := os.Stat(filepath.Join(dir, ".lock"))
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Fatalf("lock file mode = %o, want 600", mode)
	}
}

func TestTryAcquireAndRemoveIsBusyWhileHeld(t *testing.T) {
	_, root := lockDirRoot(t)
	const name = "name.reserve"
	release, held, err := TryAcquireAndRemoveIn(root, name)
	if err != nil || !held {
		t.Fatalf("first TryAcquireAndRemoveIn = %v, %v, want the lock", held, err)
	}
	defer release()
	if _, again, err := TryAcquireAndRemoveIn(root, name); err != nil || again {
		t.Fatalf("second TryAcquireAndRemoveIn = %v, %v, want busy while the first holds it", again, err)
	}
}

func TestAStatErrorOtherThanMissingIsReturned(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a path under a regular file reports its error differently on Windows")
	}
	_, root := lockDirRoot(t)
	file, err := root.Create("plain")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	defer closeFile(file)
	current, err := isPathIn(file, root, filepath.Join("plain", "child"))
	if err == nil {
		t.Fatalf("isPath under a regular file = %v, nil error: the failure must be returned, not retried", current)
	}
	if errors.Is(err, os.ErrNotExist) {
		t.Fatalf("isPath error = %v, want a failure other than a missing file", err)
	}
}
