//go:build unix

package filelock

import (
	"errors"
	"os"
	"testing"
)

func TestTryAcquireAndRemoveRemovesTheFileOnRelease(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := root.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	const name = "name.reserve"
	release, held, err := TryAcquireAndRemoveIn(root, name)
	if err != nil || !held {
		t.Fatalf("TryAcquireAndRemoveIn = %v, %v, want the lock", held, err)
	}
	release()
	if _, statErr := root.Stat(name); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("the lock file after release: %v, want it removed", statErr)
	}
	again, held, err := TryAcquireAndRemoveIn(root, name)
	if err != nil || !held {
		t.Fatalf("TryAcquireAndRemoveIn after release = %v, %v, want the lock", held, err)
	}
	again()
}

func TestAStaleHandleOfARemovedLockFileDoesNotHoldTheName(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := root.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	const name = "name.reserve"
	stale, err := openIn(root, name)
	if err != nil {
		t.Fatalf("openIn: %v", err)
	}
	defer closeFile(stale)
	releaseFirst, held, err := TryAcquireAndRemoveIn(root, name)
	if err != nil || !held {
		t.Fatalf("first TryAcquireAndRemoveIn = %v, %v, want the lock", held, err)
	}
	releaseFirst()
	releaseSecond, held, err := TryAcquireAndRemoveIn(root, name)
	if err != nil || !held {
		t.Fatalf("second TryAcquireAndRemoveIn = %v, %v, want the lock on a new file", held, err)
	}
	defer releaseSecond()

	release, state, err := attemptLockIn(stale, root, name)
	if err != nil {
		t.Fatalf("attemptLockIn of the stale handle: %v", err)
	}
	if release != nil || state != lockStale {
		t.Fatalf("the stale handle returned state %v, want lockStale: it must not hold the name", state)
	}
	if _, again, err := TryAcquireAndRemoveIn(root, name); err != nil || again {
		t.Fatalf("TryAcquireAndRemoveIn while the second holder keeps the name = %v, %v, want busy", again, err)
	}
}
