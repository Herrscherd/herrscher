//go:build unix

package sessionforge_test

import (
	"errors"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/sessionforge"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"
)

func TestPRFileRefusesANonRegularFileWithoutBlocking(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	fifo := filepath.Join(dir, "pipe")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Skipf("mkfifo: %v", err)
	}
	desk := sessionforge.NewDesk(sessionforgetest.Needs(sessionforgetest.State(t, dir, ""), nil))

	done := make(chan error, 1)
	go func() {
		_, err := desk.File(t.Context(), sessionforgetest.Session, "pipe", "2")
		done <- err
	}()
	select {
	case err := <-done:
		if !errors.Is(err, sessionforge.ErrFileNotRegular) {
			t.Fatalf("file on a named pipe = %v, want ErrFileNotRegular", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("file blocked on a named pipe")
	}
}
