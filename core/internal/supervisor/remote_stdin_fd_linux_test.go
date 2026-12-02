//go:build linux

package supervisor

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/runner"
)

func openDescriptors(t *testing.T) int {
	t.Helper()
	entries, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		t.Fatal(err)
	}
	return len(entries)
}

func awaitDescriptorsAtMost(t *testing.T, want int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for openDescriptors(t) > want {
		if time.Now().After(deadline) {
			t.Fatalf("%d descriptors open after the run, want at most %d: the bridge stdin pipe leaked", openDescriptors(t), want)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestAFailedPreparationReleasesTheBridgeStdin(t *testing.T) {
	s := remoteSupervisor(t)
	lookups := 0
	refused := false
	s.remoteDirOf = func(context.Context, runner.SSH) (string, error) {
		lookups++
		if lookups > 1 {
			refused = true
			return "", runner.ErrRemoteRuntimeDir
		}
		return remoteDirForTest, nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	before := openDescriptors(t)
	go func() {
		time.Sleep(200 * time.Millisecond)
		cancel()
	}()
	s.runBridgeCommand(ctx, ephemeralSession("s1"))
	if !refused {
		t.Fatal("the remote preparation was never refused, so the failure path did not run")
	}
	awaitDescriptorsAtMost(t, before)
}
