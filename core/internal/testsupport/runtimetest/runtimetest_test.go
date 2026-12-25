//go:build !windows

package runtimetest

import (
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/obs"
)

const longTempDir = 100

func TestTheRootIsUnderTMPDIR(t *testing.T) {
	tmp := Root(t)
	t.Setenv("TMPDIR", tmp)
	if root := Root(t); filepath.Dir(root) != tmp {
		t.Fatalf("the root %q is not under TMPDIR %q", root, tmp)
	}
}

func TestTheLayoutHoldsASocketUnderALongTMPDIR(t *testing.T) {
	base := t.TempDir()
	long := filepath.Join(base, strings.Repeat("t", max(1, longTempDir-len(base)-1)))
	if err := os.MkdirAll(long, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMPDIR", long)
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "unix", Layout(t).Socket("herrscher-probe"))
	if err != nil {
		t.Fatalf("bind under a %d byte TMPDIR: %v", len(long), err)
	}
	t.Cleanup(func() { obs.LogCleanup(listener.Close()) })
}
