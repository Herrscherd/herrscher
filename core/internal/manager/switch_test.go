package manager

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

func TestSessionSwitchRetargetsAndRestartsWithSeed(t *testing.T) {
	h, _, sup, _, _, st := newTestHandler(t, "category")
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "alpha", Vendor: "banyan", Cmd: "banyan --model banyan-opal-4-8", ResumeToken: "old"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := transcripts.Append(quietLog(), transcripts.Path(h.PartDir(), "alpha"), transcripts.Entry{Role: "user", Text: "bonjour"}); err != nil {
		t.Fatal(err)
	}
	if err := transcripts.Append(quietLog(), transcripts.Path(h.PartDir(), "alpha"), transcripts.Entry{Role: "assistant", Text: "salut"}); err != nil {
		t.Fatal(err)
	}

	var seeded []string
	h.SetSeeder(func(name, task string) bool { seeded = append(seeded, name+"|"+task); return true })

	if _, err := h.sessionSwitchRun(context.Background(), args(
		"name", "alpha", "vendor", "cedar", "cmd", "cedar --model gum-5-cedar", "handoff", "summary",
	)); err != nil {
		t.Fatalf("switch: %v", err)
	}

	got, _ := st.FindSession("alpha")
	if got.Vendor != "cedar" || got.ResumeToken != "" {
		t.Fatalf("state not re-targeted: %+v", got)
	}
	if len(sup.stopped) != 1 || len(sup.started) != 1 {
		t.Fatalf("expected one Stop then one Start, got stop=%v start=%v", sup.stopped, sup.started)
	}
	if len(seeded) != 1 {
		t.Fatalf("expected one seed injection, got %v", seeded)
	}
}

func TestSessionSwitchNoneRestartsWithoutSeed(t *testing.T) {
	h, _, sup, _, _, st := newTestHandler(t, "category")
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "beta", Vendor: "banyan", Cmd: "banyan"}, nil); err != nil {
		t.Fatal(err)
	}
	var seeded []string
	h.SetSeeder(func(name, _ string) bool { seeded = append(seeded, name); return true })

	if _, err := h.sessionSwitchRun(context.Background(), args(
		"name", "beta", "vendor", "cedar", "cmd", "cedar --model gum-5-cedar", "handoff", "none",
	)); err != nil {
		t.Fatalf("switch none: %v", err)
	}
	if len(sup.stopped) != 1 || len(sup.started) != 1 {
		t.Fatalf("handoff=none must restart the backend once, got stop=%v start=%v", sup.stopped, sup.started)
	}
	if len(sup.restarted) != 1 || sup.restarted[0].Name != "beta" ||
		sup.restarted[0].Vendor != "cedar" ||
		sup.restarted[0].Cmd != "cedar --model gum-5-cedar" {
		t.Fatalf("switch must atomically replace only beta with the persisted target, got %+v", sup.restarted)
	}
	if sup.startedCmds[0] != "cedar --model gum-5-cedar" {
		t.Fatalf("restart must use the new Cmd, got %q", sup.startedCmds[0])
	}
	if len(seeded) != 0 {
		t.Fatalf("handoff=none must inject no seed, got %v", seeded)
	}
	if got, _ := st.FindSession("beta"); got.Vendor != "cedar" {
		t.Fatal("state must still be re-targeted on none")
	}
}

func TestSessionSwitchRollsBackOnStartFailure(t *testing.T) {
	h, _, sup, _, _, st := newTestHandler(t, "category")
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "gamma", Vendor: "banyan", Cmd: "banyan --model banyan-opal-4-8", ResumeToken: "tok-old"}, nil); err != nil {
		t.Fatal(err)
	}
	h.SetSeeder(func(_, _ string) bool { return true })
	sup.stopErrs = []error{errors.New("boom")}

	_, err := h.sessionSwitchRun(context.Background(), args(
		"name", "gamma", "vendor", "cedar", "cmd", "cedar --model gum-5-cedar", "handoff", "none",
	))
	if err == nil {
		t.Fatal("expected an error when the restart fails")
	}

	got, _ := st.FindSession("gamma")
	if got.Vendor != "banyan" || got.Cmd != "banyan --model banyan-opal-4-8" {
		t.Fatalf("state not rolled back: %+v", got)
	}
	if got.ResumeToken != "tok-old" {
		t.Fatalf("resume token not restored: %q", got.ResumeToken)
	}
	if len(sup.started) != 1 {
		t.Fatalf("expected 1 Start call (the rollback only), got %v", sup.started)
	}
	if sup.startedCmds[0] != "banyan --model banyan-opal-4-8" {
		t.Fatalf("rollback restart must use the old Cmd, got %q", sup.startedCmds[0])
	}
}

func TestSessionSwitchWarnsWhenTheNewBackendCannotGate(t *testing.T) {
	h, _, _, _, _, st := newTestHandler(t, "category")
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "gamma", Vendor: "banyan", Cmd: "banyan", Approvals: "strict"}, nil); err != nil {
		t.Fatal(err)
	}
	h.SetGateResolver(func(vendor string) (string, string) {
		if vendor == "banyan" {
			return "tool", ""
		}
		return "", "agent exposes no permission hook"
	})
	out, err := plain(h.sessionSwitchRun(context.Background(), args(
		"name", "gamma", "vendor", "cypress", "cmd", "agent", "handoff", "none",
	)))
	if err != nil {
		t.Fatalf("switch: %v", err)
	}
	if !strings.Contains(out, "runs ungated") || !strings.Contains(out, "no permission hook") {
		t.Fatalf("no warning in reply: %q", out)
	}
}

func TestSessionSwitchIsQuietWhenTheNewBackendGates(t *testing.T) {
	h, _, _, _, _, st := newTestHandler(t, "category")
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "delta", Vendor: "cypress", Cmd: "agent", Approvals: "strict", Worktree: t.TempDir()}, nil); err != nil {
		t.Fatal(err)
	}
	h.SetGateResolver(func(string) (string, string) { return "tool", "" })
	out, err := plain(h.sessionSwitchRun(context.Background(), args(
		"name", "delta", "vendor", "banyan", "cmd", "banyan", "handoff", "none",
	)))
	if err != nil {
		t.Fatalf("switch: %v", err)
	}
	if strings.Contains(out, "ungated") {
		t.Fatalf("unwanted warning: %q", out)
	}
}
