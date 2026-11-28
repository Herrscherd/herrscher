//go:build linux

package host

import (
	"testing"

	"golang.org/x/sys/unix"
)

func TestHardenProcessMakesTheProcessNotDumpableAndCoreless(t *testing.T) {
	originalCore := coreLimit(t)
	if originalCore.Max == 0 {
		t.Skip("the core limit hard maximum is zero, so a non-zero core limit cannot be set")
	}
	originalDumpable := dumpable(t)
	t.Cleanup(func() {
		if err := unix.Setrlimit(unix.RLIMIT_CORE, &originalCore); err != nil {
			t.Errorf("restore core limit: %v", err)
		}
		if err := unix.Prctl(unix.PR_SET_DUMPABLE, uintptr(originalDumpable), 0, 0, 0); err != nil {
			t.Errorf("restore dumpable: %v", err)
		}
	})

	armed := originalCore
	armed.Cur = armed.Max
	if err := unix.Prctl(unix.PR_SET_DUMPABLE, 1, 0, 0, 0); err != nil {
		t.Fatalf("set dumpable: %v", err)
	}
	if err := unix.Setrlimit(unix.RLIMIT_CORE, &armed); err != nil {
		t.Fatalf("set core limit: %v", err)
	}
	if got := dumpable(t); got != 1 {
		t.Fatalf("precondition: the process must be dumpable before HardenProcess, got %d", got)
	}

	if err := HardenProcess(); err != nil {
		t.Fatalf("harden: %v", err)
	}

	if got := dumpable(t); got != 0 {
		t.Fatalf("the process must be not dumpable after HardenProcess, got %d", got)
	}
	if got := coreLimit(t); got.Cur != 0 {
		t.Fatalf("the core size limit must be zero after HardenProcess, got %d", got.Cur)
	}
}

func dumpable(t *testing.T) int {
	t.Helper()
	value, err := unix.PrctlRetInt(unix.PR_GET_DUMPABLE, 0, 0, 0, 0)
	if err != nil {
		t.Fatalf("read dumpable: %v", err)
	}
	return value
}

func coreLimit(t *testing.T) unix.Rlimit {
	t.Helper()
	var limit unix.Rlimit
	if err := unix.Getrlimit(unix.RLIMIT_CORE, &limit); err != nil {
		t.Fatalf("read core limit: %v", err)
	}
	return limit
}
