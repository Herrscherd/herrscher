package host

import (
	"errors"
	"io"
	"path/filepath"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/schedule"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestADormantSessionStaysDownUntilSessionGatewaysBindsIt(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddSession(state.Session{Name: "triage", ChannelID: "c1", Incarnation: "triage", Dormant: true}); err != nil {
		t.Fatal(err)
	}
	sessions := newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil)
	h := newHub(st, nil, nil, t.TempDir(), sessionListRegistry(t), nil, newApprovalTable(io.Discard), sessions)
	h.runtime = isolatedRuntimeDir(t)
	var bridged []string
	h.startBridge = func(sess state.Session, _ time.Duration) error {
		bridged = append(bridged, sess.Name)
		return nil
	}
	h.stopBridge = func(string) error { return nil }
	t.Cleanup(h.stopLive)

	h.reconcile(t.Context()).await(h)

	if h.isLive("triage") || len(bridged) != 0 {
		t.Fatalf("dormant session live=%t bridged=%v, want neither driver nor bridge", h.isLive("triage"), bridged)
	}
	if sessions.Seed("triage", "triggered check") {
		t.Fatal("a triggered turn reached a dormant session")
	}
	if err := st.PutSchedule(schedule.Schedule{Name: "digest", Session: "triage", Every: "30m", Task: "digest"}); err != nil {
		t.Fatal(err)
	}
	sch := newScheduler(st, st, h, sessions.Seed, time.Now, time.Minute)
	if _, notTaken := errors.AsType[*taskNotTakenError](sch.fireNow(t.Context(), "digest")); !notTaken {
		t.Fatal("a scheduled turn must not run in a dormant session")
	}
	if _, listed := st.FindSession("triage"); !listed {
		t.Fatal("the dormant session must stay listed")
	}
	if err := h.Resume("triage"); !errors.Is(err, state.ErrSessionDormant) {
		t.Fatalf("resuming a dormant session returned %v, want the dormant refusal", err)
	}
	if h.isLive("triage") || len(bridged) != 0 {
		t.Fatalf("resumed dormant session live=%t bridged=%v, want it still down", h.isLive("triage"), bridged)
	}

	if err := st.SetSessionGateways("triage", []string{"forum"}); err != nil {
		t.Fatal(err)
	}
	h.reconcile(t.Context()).await(h)

	if !h.isLive("triage") || len(bridged) != 1 {
		t.Fatalf("rebound session live=%t bridged=%v, want it started", h.isLive("triage"), bridged)
	}
}
