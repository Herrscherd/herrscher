package manager

import (
	"context"
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestSessionSwitchOfARemoteSessionKeepsItsRecordAndRestartsItsRemoteBridge(t *testing.T) {
	h, _, sup, _, _, st := newTestHandler(t, "category")
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "delta", Vendor: "banyan", Cmd: "banyan --model banyan-opal-4-8", Host: "box1", Worktree: "/srv/wt", ResumeToken: "tok-old"}, nil); err != nil {
		t.Fatal(err)
	}
	h.SetSeeder(func(_, _ string) bool { return true })
	useHosts(t, h, &fakeHosts{name: "box1"})

	if _, err := h.sessionSwitchRun(context.Background(), args(
		"name", "delta", "vendor", "cedar", "cmd", "cedar --model gum-5-cedar", "handoff", "none",
	)); err != nil {
		t.Fatal(err)
	}

	got, ok := st.FindSession("delta")
	if !ok || got.Host != "box1" || got.Worktree != "/srv/wt" || got.Vendor != "cedar" {
		t.Fatalf("record = %+v, want the same session on box1 under cedar", got)
	}
	if got.ResumeToken != "" {
		t.Fatalf("ResumeToken = %q, want the backend-specific token dropped by the runtime change", got.ResumeToken)
	}
	if len(sup.restarted) != 1 || sup.restarted[0].Host != "box1" {
		t.Fatalf("restarted = %+v, want one restart of the bridge still bound to box1", sup.restarted)
	}
}

func TestSessionSwitchOfARemoteSessionRestoresItsRecordWhenTheRemoteRestartFails(t *testing.T) {
	h, _, sup, _, _, st := newTestHandler(t, "category")
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "delta", Vendor: "banyan", Cmd: "banyan --model banyan-opal-4-8", Host: "box1", Worktree: "/srv/wt", ResumeToken: "tok-old"}, nil); err != nil {
		t.Fatal(err)
	}
	h.SetSeeder(func(_, _ string) bool { return true })
	useHosts(t, h, &fakeHosts{name: "box1"})
	sup.stopErrs = []error{errors.New("ssh: connection refused")}

	if _, err := h.sessionSwitchRun(context.Background(), args(
		"name", "delta", "vendor", "cedar", "cmd", "cedar --model gum-5-cedar", "handoff", "none",
	)); err == nil {
		t.Fatal("a remote restart that fails reported success")
	}

	got, _ := st.FindSession("delta")
	if got.Vendor != "banyan" || got.Host != "box1" || got.ResumeToken != "tok-old" {
		t.Fatalf("record = %+v, want the prior runtime, box1 and tok-old back", got)
	}
}
