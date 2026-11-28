//go:build linux

package host

import (
	"testing"

	"golang.org/x/sys/unix"
)

func TestHardenProcessMakesTheProcessNotDumpable(t *testing.T) {
	before, err := unix.PrctlRetInt(unix.PR_GET_DUMPABLE, 0, 0, 0, 0)
	if err != nil {
		t.Fatalf("read dumpable: %v", err)
	}
	t.Cleanup(func() {
		if restoreErr := unix.Prctl(unix.PR_SET_DUMPABLE, uintptr(before), 0, 0, 0); restoreErr != nil {
			t.Errorf("restore dumpable: %v", restoreErr)
		}
	})

	if err = HardenProcess(); err != nil {
		t.Fatalf("harden: %v", err)
	}
	after, err := unix.PrctlRetInt(unix.PR_GET_DUMPABLE, 0, 0, 0, 0)
	if err != nil {
		t.Fatalf("read dumpable after harden: %v", err)
	}
	if after != 0 {
		t.Fatalf("the process must be not dumpable after HardenProcess, got %d", after)
	}
}
