//go:build windows

package filelock

import (
	"os"
	"testing"
)

func TestAReservationIsReusableAfterItsHolderEnds(t *testing.T) {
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
	first, held, err := TryAcquireAndRemoveIn(root, name)
	if err != nil || !held {
		t.Fatalf("first TryAcquireAndRemoveIn = %v, %v, want the lock", held, err)
	}
	first()
	second, held, err := TryAcquireAndRemoveIn(root, name)
	if err != nil || !held {
		t.Fatalf("TryAcquireAndRemoveIn after the holder ended = %v, %v, want the name reusable", held, err)
	}
	second()
}
