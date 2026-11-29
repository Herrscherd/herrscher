//go:build unix

package rtk

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestPipeKillsTheWholeGroupOnTimeout(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "grandchild.pid")
	path := fakeRTK(t, `cat >/dev/null; sleep 30 & echo $! > `+pidFile+`; wait`)
	if _, ok := Pipe(context.Background(), path, "rg", strings.NewReader("raw")); ok {
		t.Fatal("a slow rtk filtered")
	}
	raw, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatalf("the fake rtk did not start its grandchild: %v", err)
	}
	pid, err := strconv.Atoi(string(bytes.TrimSpace(raw)))
	if err != nil {
		t.Fatalf("grandchild pid %q: %v", raw, err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for syscall.Kill(pid, 0) == nil {
		if time.Now().After(deadline) {
			t.Fatalf("grandchild %d survived the timeout of its rtk", pid)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
