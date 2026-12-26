package manager

import (
	"context"
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestSessionCreateRefusesADisabledBackend(t *testing.T) {
	h, _, sup, _, _, st := newTestHandler(t, "")
	h.SetBackendEnabled(func(vendor string) bool { return vendor != "cedar" })
	if err := st.SetHome(state.HomeRef{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}

	_, err := h.sessionCreateRun(localCtx(), args("name", "demo", "vendor", "cedar"))
	disabled, ok := errors.AsType[*BackendDisabledError](err)
	if !ok || disabled.Vendor != "cedar" {
		t.Fatalf("create error = %v, want a BackendDisabledError for cedar", err)
	}
	if _, found := st.FindSession("demo"); found {
		t.Fatal("session persisted on a disabled backend")
	}
	if len(sup.started) != 0 {
		t.Fatalf("bridge started on a disabled backend: %v", sup.started)
	}
}

func TestSessionCreateOnAnEnabledBackendIsNotRefusedForTheSwitch(t *testing.T) {
	h, _, _, _, _, st := newTestHandler(t, "")
	h.SetBackendEnabled(func(vendor string) bool { return vendor != "banyan" })
	if err := st.SetHome(state.HomeRef{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}

	_, err := h.sessionCreateRun(localCtx(), args("name", "demo", "vendor", "cedar"))
	if _, ok := errors.AsType[*BackendDisabledError](err); ok {
		t.Fatalf("create on an enabled backend refused for the switch: %v", err)
	}
}

func TestSessionSwitchRefusesADisabledBackendAndKeepsTheOpenSession(t *testing.T) {
	h, _, sup, _, _, st := newTestHandler(t, "category")
	h.SetBackendEnabled(func(vendor string) bool { return vendor != "cedar" })
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "gamma", Vendor: "banyan", Cmd: "banyan"}, nil); err != nil {
		t.Fatal(err)
	}

	_, err := h.sessionSwitchRun(context.Background(), args("name", "gamma", "vendor", "cedar", "cmd", "cedar --model gum-5-cedar", "handoff", "none"))
	disabled, ok := errors.AsType[*BackendDisabledError](err)
	if !ok || disabled.Vendor != "cedar" {
		t.Fatalf("switch error = %v, want a BackendDisabledError for cedar", err)
	}
	got, _ := st.FindSession("gamma")
	if got.Vendor != "banyan" || got.Cmd != "banyan" {
		t.Fatalf("refused switch re-targeted the session: %+v", got)
	}
	if len(sup.stopped) != 0 || len(sup.started) != 0 || len(sup.restarted) != 0 {
		t.Fatalf("refused switch touched the running backend: stop=%v start=%v restart=%v", sup.stopped, sup.started, sup.restarted)
	}
}
