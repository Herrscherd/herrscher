//go:build !windows

package host

import (
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/runtimedir"
)

func TestTheShortRootIsUnderTMPDIR(t *testing.T) {
	tmp, err := mkdirSocketFallback("hs-tmp-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if removeErr := os.RemoveAll(tmp); removeErr != nil {
			t.Error(removeErr)
		}
	})
	t.Setenv("TMPDIR", tmp)
	dir, err := makeShortRoot()
	if err != nil {
		t.Fatalf("makeShortRoot: %v", err)
	}
	t.Cleanup(func() {
		if removeErr := os.RemoveAll(dir); removeErr != nil {
			t.Error(removeErr)
		}
	})
	if filepath.Dir(dir) != tmp {
		t.Fatalf("the short root %q is not under TMPDIR %q", dir, tmp)
	}
}

func TestTheShortRootHoldsASocketUnderALongTMPDIR(t *testing.T) {
	base := t.TempDir()
	long := filepath.Join(base, strings.Repeat("t", max(1, 100-len(base)-1)))
	if err := os.MkdirAll(long, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMPDIR", long)
	dir, err := makeShortRoot()
	if err != nil {
		t.Fatalf("makeShortRoot: %v", err)
	}
	t.Cleanup(func() {
		if removeErr := os.RemoveAll(dir); removeErr != nil {
			t.Error(removeErr)
		}
	})
	layout, err := runtimedir.At(dir)
	if err != nil {
		t.Fatalf("the short root %q under a %d byte TMPDIR is refused: %v", dir, len(long), err)
	}
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "unix", layout.Socket("herrscher-probe"))
	if err != nil {
		t.Fatalf("bind under a %d byte TMPDIR: %v", len(long), err)
	}
	t.Cleanup(func() { obs.LogCleanup(listener.Close()) })
}
