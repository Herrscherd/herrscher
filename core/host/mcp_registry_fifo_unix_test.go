//go:build unix

package host

import (
	"context"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestMCPImportRefusesAFifoWithoutBlocking(t *testing.T) {
	cmds, _ := mcpTestRegistry(t, fakeProbe("", false))
	fifo := filepath.Join(t.TempDir(), "pipe")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := cmds[verbMCPImport].Run(context.Background(), contracts.Input{Args: map[string]string{paramMCPFrom: fifo}})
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
