//go:build windows

package filelock

import (
	"path/filepath"
	"testing"
)

func TestAReservationIsReusableAfterItsHolderEnds(t *testing.T) {
	path := filepath.Join(t.TempDir(), "name.reserve")
	first, held, err := TryAcquireAndRemove(path)
	if err != nil || !held {
		t.Fatalf("first TryAcquireAndRemove = %v, %v, want the lock", held, err)
	}
	first()
	second, held, err := TryAcquireAndRemove(path)
	if err != nil || !held {
		t.Fatalf("TryAcquireAndRemove after the holder ended = %v, %v, want the name reusable", held, err)
	}
	second()
}
