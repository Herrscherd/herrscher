//go:build unix || windows

package filelock

import (
	"testing"
)

func TestTryLockReportsALockHeldByAnotherOpen(t *testing.T) {
	_, root := lockDirRoot(t)
	first, err := OpenIn(root, ".lock")
	if err != nil {
		t.Fatalf("OpenIn first: %v", err)
	}
	if locked, lockErr := TryLock(first); lockErr != nil || !locked {
		t.Fatalf("TryLock of a free lock = %v, %v; want true, nil", locked, lockErr)
	}

	second, err := OpenIn(root, ".lock")
	if err != nil {
		t.Fatalf("OpenIn second: %v", err)
	}
	if locked, err := TryLock(second); err != nil || locked {
		t.Fatalf("TryLock while another open holds it = %v, %v; want false, nil", locked, err)
	}

	if err := first.Close(); err != nil {
		t.Fatalf("Close first: %v", err)
	}
	if locked, err := TryLock(second); err != nil || !locked {
		t.Fatalf("TryLock after release = %v, %v; want true, nil", locked, err)
	}
	if err := second.Close(); err != nil {
		t.Fatalf("Close second: %v", err)
	}
}
