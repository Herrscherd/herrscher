package manager

import (
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type slotGuard struct {
	held map[string]bool
}

func (g *slotGuard) claim(name string) (func(), bool) {
	if g.held[name] {
		return nil, false
	}
	g.held[name] = true
	return func() { g.held[name] = false }, true
}

func (g *slotGuard) start(name string) (func(), bool) {
	return g.claim(name)
}

func slotGuardHandler(t *testing.T) (*Handler, *fakeSup, *state.State, *slotGuard) {
	t.Helper()
	h, _, sup, _, _, st := newTestHandler(t, "category")
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "s1", Vendor: "banyan", Cmd: "banyan", Archived: true}, nil); err != nil {
		t.Fatal(err)
	}
	guard := &slotGuard{held: make(map[string]bool)}
	h.SetSessionClaim(guard.claim)
	h.SetSessionStart(guard.start)
	return h, sup, st, guard
}

func TestAResumeIsRefusedWhileAnAccountCopyHoldsTheSession(t *testing.T) {
	h, sup, st, guard := slotGuardHandler(t)
	if _, ok := guard.claim("s1"); !ok {
		t.Fatal("the copy could not take the session")
	}

	_, err := h.sessionResumeRun(localCtx(), args("name", "s1"))
	if !errors.Is(err, ErrSessionInTurn) {
		t.Fatalf("resume err = %v, want ErrSessionInTurn", err)
	}
	if len(sup.started) != 0 {
		t.Fatalf("a refused resume must not start the session: %v", sup.started)
	}
	if sess, _ := st.FindSession("s1"); !sess.Archived {
		t.Fatal("a refused resume must leave the session archived")
	}
}

func TestAResumeIsAcceptedOnceTheAccountCopyReleasesTheSession(t *testing.T) {
	h, sup, st, guard := slotGuardHandler(t)
	release, _ := guard.claim("s1")
	release()

	if _, err := h.sessionResumeRun(localCtx(), args("name", "s1")); err != nil {
		t.Fatalf("resume after the copy released the session: %v", err)
	}
	if len(sup.started) != 1 {
		t.Fatalf("started = %v, want the resumed session", sup.started)
	}
	if sess, _ := st.FindSession("s1"); sess.Archived {
		t.Fatal("the resumed session must be live")
	}
	if guard.held["s1"] {
		t.Fatal("the resume must release the session when it ends")
	}
}

func TestASwitchIsRefusedWhileAStartHoldsTheSession(t *testing.T) {
	h, sup, st, guard := slotGuardHandler(t)
	if _, err := h.sessionResumeRun(localCtx(), args("name", "s1")); err != nil {
		t.Fatalf("resume: %v", err)
	}
	guard.held["s1"] = true

	err := runSwitch(h, "cedar", "cedar")
	if !errors.Is(err, ErrSessionInTurn) {
		t.Fatalf("switch err = %v, want ErrSessionInTurn", err)
	}
	if len(sup.restarted) != 0 {
		t.Fatalf("a refused switch must not restart the session: %d restarts", len(sup.restarted))
	}
	if sess, _ := st.FindSession("s1"); sess.Vendor != "banyan" {
		t.Fatalf("a refused switch changed the session: %+v", sess)
	}
}
