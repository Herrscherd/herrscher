//go:build !windows

package supervisor

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func bridgeStandIn(t *testing.T, name string) *Supervisor {
	t.Helper()
	bin, err := exec.LookPath(name)
	if err != nil {
		t.Fatal(err)
	}
	return New(context.Background(), Needs{Bin: bin, Layout: testLayout(t)})
}

func exitStages(ctx context.Context, s *Supervisor) []Stage {
	var stages []Stage
	s.needs.Failed = func(_ Session, stage Stage, _ error) {
		stages = append(stages, stage)
	}
	s.runBridgeCommand(ctx, Session{Name: "revue", ChannelID: "chan", Command: "backend"})
	return stages
}

func TestBridgeEndingWithAFailingExitIsReportedAsExited(t *testing.T) {
	stages := exitStages(context.Background(), bridgeStandIn(t, "false"))
	if len(stages) != 1 || stages[0] != StageExited {
		t.Fatalf("stages = %v, want one StageExited for a bridge that failed on its own", stages)
	}
}

func TestBridgeEndingCleanlyIsNotReported(t *testing.T) {
	if stages := exitStages(context.Background(), bridgeStandIn(t, "true")); len(stages) != 0 {
		t.Fatalf("stages = %v, want none for a bridge that ended with status 0", stages)
	}
}

func longRunningBridge(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "bridge")
	if err := os.WriteFile(path, []byte("#!/bin/sh\nexec sleep 30\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestBridgeStoppedByTheOperatorIsNotReported(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	time.AfterFunc(200*time.Millisecond, cancel)
	started := time.Now()
	stages := exitStages(ctx, bridgeStandIn(t, longRunningBridge(t)))
	if time.Since(started) > 10*time.Second {
		t.Fatal("bridge outlived the operator stop")
	}
	if len(stages) != 0 {
		t.Fatalf("stages = %v, want none for a bridge the operator stopped while running", stages)
	}
}
