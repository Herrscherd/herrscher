package manager

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/home"
	"github.com/Herrscherd/herrscher/core/internal/session/launch"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

func switchGuardHandler(t *testing.T, busy func(string) bool, missing ...string) (*Handler, *fakeSup, *state.State) {
	t.Helper()
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "s1", ChannelID: "42", Type: "text", Vendor: "banyan", Cmd: "banyan"}, nil); err != nil {
		t.Fatal(err)
	}
	sup := &fakeSup{}
	h := NewHandler(clitext.NewMessages(), homesOf(home.Needs{Home: &fakeChannelAdmin{}}), sup, &fakeWT{path: t.TempDir(), scratchBase: t.TempDir()}, &fakeForge{}, agent.NewStore(t.TempDir()), st, nil, noCallGated("agent exposes no permission hook"), t.TempDir(), []string{"chat"}, registrySource(st), transcripts.NewCache(quietLog()))
	launchWorld(h).Missing = missing
	if busy != nil {
		h.SetSessionClaim(func(name string) (func(), bool) { return func() {}, !busy(name) })
	}
	return h, sup, st
}

func runSwitch(h *Handler, vendor, cmd string) error {
	_, err := h.sessionSwitchRun(context.Background(), args("name", "s1", "vendor", vendor, "cmd", cmd, "handoff", "none"))
	return err
}

func TestSwitchRefusesTheRuntimeTheSessionAlreadyRuns(t *testing.T) {
	h, sup, st := switchGuardHandler(t, nil)

	err := runSwitch(h, "banyan", "banyan")
	if !errors.Is(err, launch.ErrSwitchSameRuntime) {
		t.Fatalf("err = %v, want ErrSwitchSameRuntime", err)
	}
	if len(sup.restarted) != 0 {
		t.Fatalf("a refused switch must not restart the session: %d restarts", len(sup.restarted))
	}
	if sess, _ := st.FindSession("s1"); sess.Vendor != "banyan" || sess.Cmd != "banyan" {
		t.Fatalf("a refused switch changed the session: %+v", sess)
	}
}

func TestSwitchRefusesAProviderThatIsNotInstalled(t *testing.T) {
	h, sup, st := switchGuardHandler(t, nil, "cedar")

	err := runSwitch(h, "cedar", "cedar")
	if !errors.Is(err, launch.ErrVendorNotInstalled) {
		t.Fatalf("err = %v, want ErrVendorNotInstalled", err)
	}
	if len(sup.restarted) != 0 {
		t.Fatalf("a refused switch must not restart the session: %d restarts", len(sup.restarted))
	}
	if sess, _ := st.FindSession("s1"); sess.Vendor != "banyan" {
		t.Fatalf("a refused switch changed the session: %+v", sess)
	}
}

func TestSwitchRefusesASessionThatIsInATurn(t *testing.T) {
	h, sup, st := switchGuardHandler(t, func(string) bool { return true })

	err := runSwitch(h, "cedar", "cedar")
	if !errors.Is(err, ErrSessionInTurn) {
		t.Fatalf("err = %v, want ErrSessionInTurn", err)
	}
	if len(sup.restarted) != 0 {
		t.Fatalf("a refused switch must not restart the session: %d restarts", len(sup.restarted))
	}
	if sess, _ := st.FindSession("s1"); sess.Vendor != "banyan" {
		t.Fatalf("a refused switch changed the session: %+v", sess)
	}
}

func TestSwitchGoesThroughToAnInstalledProviderBetweenTurns(t *testing.T) {
	h, sup, st := switchGuardHandler(t, func(string) bool { return false })

	if err := runSwitch(h, "cedar", "cedar"); err != nil {
		t.Fatalf("switch = %v", err)
	}
	if len(sup.restarted) != 1 {
		t.Fatalf("restarts = %d, want 1", len(sup.restarted))
	}
	if sess, _ := st.FindSession("s1"); sess.Vendor != "cedar" {
		t.Fatalf("session vendor = %q, want cedar", sess.Vendor)
	}
}
