//go:build !windows

package host

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTheShortRootIsUnderTMPDIR(t *testing.T) {
	tmp := t.TempDir()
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
