//go:build unix

package mcpcmd_test

import (
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestMCPImportRefusesAFifoWithoutBlocking(t *testing.T) {
	desk := newDesk(t, setup{probe: answering("", false)})
	fifo := filepath.Join(t.TempDir(), "pipe")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := desk.run(t, "import", args{"from": fifo})
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("import of a fifo must be refused")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the import blocked on the fifo instead of refusing it")
	}
}
