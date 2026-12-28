package supervisor

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func TestALaunchLoopDoesNotStartABridgeWhoseFolderIsGone(t *testing.T) {
	var stages []Stage
	sup := New(context.Background(), Needs{
		Bin:    "/bin/true",
		Layout: testLayout(t),
		Failed: func(_ Session, stage Stage, _ error) { stages = append(stages, stage) },
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	bridgeStarted := false
	sup.runBridge = func(context.Context, Session) {
		bridgeStarted = true
		cancel()
	}

	sup.runLoop(ctx, Session{Name: "gone", Dir: filepath.Join(t.TempDir(), "missing")})

	if bridgeStarted {
		t.Fatal("the bridge was started for a folder that is gone")
	}
	if len(stages) != 1 || stages[0] != StageWorkdir {
		t.Fatalf("failures = %v, want one StageWorkdir report", stages)
	}
}

func TestAFolderlessSessionIsNotTakenForAGoneOne(t *testing.T) {
	if _, gone := MissingDir(Session{Name: "remote", Host: "box", Dir: filepath.Join(t.TempDir(), "missing")}); gone {
		t.Fatal("a remote session's folder lives on its host, it is not missing here")
	}
	if _, gone := MissingDir(Session{Name: "bare"}); gone {
		t.Fatal("a session without a folder is not missing one")
	}
}

func TestAGoneFolderRunLeavesNoRunBehindToBlockALaterStart(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	reported := make(chan struct{}, 1)
	sup := New(ctx, Needs{
		Bin:    "/bin/true",
		Layout: testLayout(t),
		Failed: func(Session, Stage, error) { reported <- struct{}{} },
	})
	sess := Session{Name: "gone", Dir: filepath.Join(t.TempDir(), "missing")}

	if err := sup.StartWithin(sess, time.Second); err != nil {
		t.Fatal(err)
	}
	select {
	case <-reported:
	case <-time.After(5 * time.Second):
		t.Fatal("the folder that is gone was never reported")
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		sup.mu.Lock()
		_, registered := sup.runs[sess.Name]
		sup.mu.Unlock()
		if !registered {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("the run of a session whose folder is gone stays registered, so a later start is a no-op")
		}
		time.Sleep(time.Millisecond)
	}
}
