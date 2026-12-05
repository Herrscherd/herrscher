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
	path := filepath.Join(t.TempDir(), ".lock")
	release, err := Acquire(t.Context(), path)
	if err != nil {
		t.Fatalf("first Acquire: %v", err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	if _, err = Acquire(ctx, path); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("second Acquire while held = %v, want the context error", err)
	}

	release()
	again, err := Acquire(t.Context(), path)
	if err != nil {
		t.Fatalf("Acquire after release: %v", err)
	}
	again()
}

func TestAcquireCreatesTheLockFileOwnerOnly(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("file modes carry no owner-only meaning on windows")
	}
	path := filepath.Join(t.TempDir(), ".lock")
	release, err := Acquire(t.Context(), path)
	if err != nil {
		t.Fatalf("Acquire: %v", err)
	}
	defer release()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Fatalf("lock file mode = %o, want 600", mode)
	}
}

func TestTryAcquireAndRemoveIsBusyWhileHeld(t *testing.T) {
	path := filepath.Join(t.TempDir(), "name.reserve")
	release, held, err := TryAcquireAndRemove(path)
	if err != nil || !held {
		t.Fatalf("first TryAcquireAndRemove = %v, %v, want the lock", held, err)
	}
	defer release()
	if _, again, err := TryAcquireAndRemove(path); err != nil || again {
		t.Fatalf("second TryAcquireAndRemove = %v, %v, want busy while the first holds it", again, err)
	}
}

func TestTryAcquireAndRemoveRemovesTheFileOnRelease(t *testing.T) {
	path := filepath.Join(t.TempDir(), "name.reserve")
	release, held, err := TryAcquireAndRemove(path)
	if err != nil || !held {
		t.Fatalf("TryAcquireAndRemove = %v, %v, want the lock", held, err)
	}
	release()
	if _, statErr := os.Stat(path); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("the lock file after release: %v, want it removed", statErr)
	}
	again, held, err := TryAcquireAndRemove(path)
	if err != nil || !held {
		t.Fatalf("TryAcquireAndRemove after release = %v, %v, want the lock", held, err)
	}
	again()
}

func TestAStaleHandleOfARemovedLockFileDoesNotHoldTheName(t *testing.T) {
	path := filepath.Join(t.TempDir(), "name.reserve")
	stale, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	releaseFirst, held, err := TryAcquireAndRemove(path)
	if err != nil || !held {
		t.Fatalf("first TryAcquireAndRemove = %v, %v, want the lock", held, err)
	}
	releaseFirst()
	releaseSecond, held, err := TryAcquireAndRemove(path)
	if err != nil || !held {
		t.Fatalf("second TryAcquireAndRemove = %v, %v, want the lock on a new file", held, err)
	}
	defer releaseSecond()

	release, state, err := attemptLock(stale, path)
	if err != nil {
		t.Fatalf("attemptLock of the stale handle: %v", err)
	}
	if release != nil || state != lockStale {
		t.Fatalf("the stale handle returned state %v, want lockStale: it must not hold the name", state)
	}
	if _, again, err := TryAcquireAndRemove(path); err != nil || again {
		t.Fatalf("TryAcquireAndRemove while the second holder keeps the name = %v, %v, want busy", again, err)
	}
}

func TestAStatErrorOtherThanMissingIsReturned(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a path under a regular file reports its error differently on Windows")
	}
	dir := t.TempDir()
	base := filepath.Join(dir, "plain")
	file, err := Open(base)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer closeFile(file)
	current, err := isPath(file, filepath.Join(base, "child"))
	if err == nil {
		t.Fatalf("isPath under a regular file = %v, nil error: the failure must be returned, not retried", current)
	}
	if errors.Is(err, os.ErrNotExist) {
		t.Fatalf("isPath error = %v, want a failure other than a missing file", err)
	}
}
