package fleet

import (
	"context"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestALaunchReturnsWhenABackgroundChildKeepsTheOutputOpen(t *testing.T) {
	started := time.Now()
	output, err := execLaunch(context.Background(), []string{"sh", "-c", "sleep 20 & echo up"})
	if err != nil {
		t.Fatalf("execLaunch = %v, want success", err)
	}
	if elapsed := time.Since(started); elapsed > 15*time.Second {
		t.Fatalf("execLaunch returned after %v, the background child held the output", elapsed)
	}
	if !strings.Contains(string(output), "up") {
		t.Fatalf("output = %q, want what the command printed", output)
	}
}

func TestTheLaunchOutputIsBounded(t *testing.T) {
	output, err := execLaunch(context.Background(), []string{"sh", "-c", "head -c 200000 /dev/zero"})
	if err != nil {
		t.Fatalf("execLaunch = %v, want success", err)
	}
	if len(output) > launchOutputCap {
		t.Fatalf("output is %d bytes, want at most %d", len(output), launchOutputCap)
	}
}

type silentMachine struct{}

func (silentMachine) Command(ctx context.Context, _ string, _ ...string) *exec.Cmd {
	return exec.CommandContext(ctx, "sleep", "30")
}

func (silentMachine) Copy(ctx context.Context, _, _ string) *exec.Cmd {
	return exec.CommandContext(ctx, "sleep", "30")
}

func (silentMachine) Describe() string { return "silent" }

func TestTheLocalMeasuresDoNotWaitForAMachineThatNeverAnswers(t *testing.T) {
	started := time.Now()
	measures := readLocal(context.Background(), silentMachine{})
	if elapsed := time.Since(started); elapsed > 2*localLimit+3*time.Second {
		t.Fatalf("readLocal returned after %v, want a bounded wait", elapsed)
	}
	if measures.Load != nil || measures.Cores != nil {
		t.Fatalf("readLocal = %+v, want absent measures from a machine that never answers", measures)
	}
}
