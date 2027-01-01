package host

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/access/admission"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestASessionRestartsTheDaemonOncePerWindowAcrossRestarts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	st, err := state.LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 11, 26, 9, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	restarts := admission.NewRestarts(st, clock)
	if err = restarts.Admit("s1"); err != nil {
		t.Fatalf("first restart: %v", err)
	}
	reloaded, err := state.LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	next := admission.NewRestarts(reloaded, clock)
	now = now.Add(admission.RestartWindow / 2)
	if err = next.Admit("s1"); err == nil {
		t.Fatal("an update inside the window, from the daemon that came back, was admitted")
	}
	if err = next.Admit("s2"); err != nil {
		t.Fatalf("another session's restart: %v", err)
	}
	now = now.Add(admission.RestartWindow)
	if err = next.Admit("s1"); err != nil {
		t.Fatalf("restart after the window: %v", err)
	}
	resumes, err := reloaded.TakeRestartResumes()
	if err != nil || len(resumes) != 2 {
		t.Fatalf("resumes = %v, %v, want s1 and s2 told to carry on", resumes, err)
	}
}
