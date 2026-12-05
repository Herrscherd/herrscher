//go:build !windows

package filelock

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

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
