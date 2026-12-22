//go:build unix

package host

import (
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestPRFileRefusesANonRegularFileWithoutBlocking(t *testing.T) {
	dir := prFixtureRepo(t)
	fifo := filepath.Join(dir, "pipe")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Skipf("mkfifo: %v", err)
	}
	reg := prRegistry(t, prState(t, dir, ""), refusingOpener(t))

	done := make(chan error, 1)
	go func() {
		_, err := runPR(t, reg, verbPRFile, "--name", "alpha", "--path", "pipe", "--line", "2", "--json")
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("file accepted a named pipe")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("file blocked on a named pipe")
	}
}
