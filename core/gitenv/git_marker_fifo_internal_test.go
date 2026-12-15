//go:build unix

package gitenv

import (
	"errors"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestAFifoNamedGitIsRefusedWithoutBlocking(t *testing.T) {
	top := t.TempDir()
	if err := syscall.Mkfifo(filepath.Join(top, gitMarker), 0o600); err != nil {
		t.Fatal(err)
	}

	outcome := make(chan error, 1)
	go func() {
		_, _, err := ownLocations(top, nil)
		outcome <- err
	}()

	select {
	case err := <-outcome:
		if _, refused := errors.AsType[WorktreeRedirectError](err); !refused {
			t.Fatalf("err = %v, want WorktreeRedirectError", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("ownLocations blocked on a FIFO named .git")
	}
}
