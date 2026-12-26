package manager

import (
	"errors"
	"testing"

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
