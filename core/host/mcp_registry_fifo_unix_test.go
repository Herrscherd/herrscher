//go:build !windows

package host

import (
	"path/filepath"
	"syscall"
	"testing"
)

func TestMCPImportRefusesAFifoWithoutBlocking(t *testing.T) {
	cmds, _ := mcpTestRegistry(t, fakeProbe("", false))
	fifo := filepath.Join(t.TempDir(), "pipe")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := runMCP(t, cmds, verbMCPImport, map[string]string{paramMCPFrom: fifo})
	if err == nil {
		t.Fatal("import of a fifo must be refused")
	}
}
