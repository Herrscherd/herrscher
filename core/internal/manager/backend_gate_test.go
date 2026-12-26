package manager

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

var errConfigUnreadable = errors.New("config unreadable")

func onlyCedarOff(vendor string) (bool, error) { return vendor != "cedar", nil }

func cedarByCmdOrModel(requested, cmd, modelID string) string {
	if requested != "" {
		return requested
	}
	if strings.HasPrefix(cmd, "cedar") || modelID == "gw-cedar-1" {
		return "cedar"
	}
	return ""
}

func TestSessionCreateRefusesADisabledBackend(t *testing.T) {
	h, _, sup, _, _, st := newTestHandler(t, "")
	h.SetBackendEnabled(onlyCedarOff)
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
	h.SetBackendEnabled(func(vendor string) (bool, error) { return vendor != "banyan", nil })
	if err := st.SetHome(state.HomeRef{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}

	_, err := h.sessionCreateRun(localCtx(), args("name", "demo", "vendor", "cedar"))
	if _, ok := errors.AsType[*BackendDisabledError](err); ok {
		t.Fatalf("create on an enabled backend refused for the switch: %v", err)
	}
}

func TestSessionCreateRefusesADisabledBackendReachedByItsCommandOnly(t *testing.T) {
	h, _, sup, _, _, st := newTestHandler(t, "")
	h.SetBackendEnabled(onlyCedarOff)
	h.SetEffectiveVendor(cedarByCmdOrModel)
	if err := st.SetHome(state.HomeRef{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}

	_, err := h.sessionCreateRun(localCtx(), args("name", "demo", "cmd", "cedar --model gum-5-cedar"))
	disabled, ok := errors.AsType[*BackendDisabledError](err)
	if !ok || disabled.Vendor != "cedar" {
		t.Fatalf("create by command = %v, want a BackendDisabledError for cedar", err)
	}
	if _, found := st.FindSession("demo"); found || len(sup.started) != 0 {
		t.Fatalf("session created on a disabled backend reached by its command: found %v started %v", found, sup.started)
	}
}

func TestSessionCreateRefusesADisabledBackendReachedByItsModelOnly(t *testing.T) {
	h, _, sup, _, _, st := newTestHandler(t, "")
	h.SetBackendEnabled(onlyCedarOff)
	h.SetEffectiveVendor(cedarByCmdOrModel)
	knownVendorModels(h)
	if err := st.SetHome(state.HomeRef{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}

	_, err := h.sessionCreateRun(localCtx(), args("name", "demo", "model", "gw-cedar-1"))
	disabled, ok := errors.AsType[*BackendDisabledError](err)
	if !ok || disabled.Vendor != "cedar" {
		t.Fatalf("create by model = %v, want a BackendDisabledError for cedar", err)
	}
	if _, found := st.FindSession("demo"); found || len(sup.started) != 0 {
		t.Fatalf("session created on a disabled backend reached by its model: found %v started %v", found, sup.started)
	}
}

func TestSessionCreateRefusesWhenTheConfigIsUnreadable(t *testing.T) {
	h, _, sup, _, _, st := newTestHandler(t, "")
	h.SetBackendEnabled(func(string) (bool, error) { return false, errConfigUnreadable })
	if err := st.SetHome(state.HomeRef{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}

	_, err := h.sessionCreateRun(localCtx(), args("name", "demo", "vendor", "cedar"))
	if !errors.Is(err, errConfigUnreadable) {
		t.Fatalf("create error = %v, want the unreadable config error", err)
	}
	if _, found := st.FindSession("demo"); found || len(sup.started) != 0 {
		t.Fatalf("session created while the config is unreadable: found %v started %v", found, sup.started)
	}
}

func TestSessionSwitchRefusesADisabledBackendAndKeepsTheOpenSession(t *testing.T) {
	h, _, sup, _, _, st := newTestHandler(t, "category")
	h.SetBackendEnabled(onlyCedarOff)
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

func TestSessionSwitchRefusesADisabledBackendReachedByItsCommandOnly(t *testing.T) {
	h, _, sup, _, _, st := newTestHandler(t, "category")
	h.SetBackendEnabled(onlyCedarOff)
	h.SetEffectiveVendor(cedarByCmdOrModel)
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "gamma", Vendor: "banyan", Cmd: "banyan"}, nil); err != nil {
		t.Fatal(err)
	}

	_, err := h.sessionSwitchRun(context.Background(), args("name", "gamma", "cmd", "cedar --model gum-5-cedar", "handoff", "none"))
	if disabled, ok := errors.AsType[*BackendDisabledError](err); !ok || disabled.Vendor != "cedar" {
		t.Fatalf("switch by command = %v, want a BackendDisabledError for cedar", err)
	}
	got, _ := st.FindSession("gamma")
	if got.Vendor != "banyan" || got.Cmd != "banyan" {
		t.Fatalf("refused switch by command re-targeted the session: %+v", got)
	}
	if len(sup.stopped) != 0 || len(sup.started) != 0 || len(sup.restarted) != 0 {
		t.Fatalf("refused switch by command touched the running backend: stop=%v start=%v restart=%v", sup.stopped, sup.started, sup.restarted)
	}
}

func TestSessionSwitchRefusesADisabledBackendReachedByItsModelOnly(t *testing.T) {
	h, _, sup, _, _, st := newTestHandler(t, "category")
	h.SetBackendEnabled(onlyCedarOff)
	h.SetEffectiveVendor(cedarByCmdOrModel)
	knownVendorModels(h)
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "gamma", Vendor: "banyan", Cmd: "banyan"}, nil); err != nil {
		t.Fatal(err)
	}

	_, err := h.sessionSwitchRun(context.Background(), args("name", "gamma", "model", "gw-cedar-1", "handoff", "none"))
	if disabled, ok := errors.AsType[*BackendDisabledError](err); !ok || disabled.Vendor != "cedar" {
		t.Fatalf("switch by model = %v, want a BackendDisabledError for cedar", err)
	}
	got, _ := st.FindSession("gamma")
	if got.Vendor != "banyan" || got.Cmd != "banyan" {
		t.Fatalf("refused switch by model re-targeted the session: %+v", got)
	}
	if len(sup.stopped) != 0 || len(sup.started) != 0 || len(sup.restarted) != 0 {
		t.Fatalf("refused switch by model touched the running backend: stop=%v start=%v restart=%v", sup.stopped, sup.started, sup.restarted)
	}
}

func TestSessionSwitchRefusesWhenTheConfigIsUnreadable(t *testing.T) {
	h, _, sup, _, _, st := newTestHandler(t, "category")
	h.SetBackendEnabled(func(string) (bool, error) { return false, errConfigUnreadable })
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "gamma", Vendor: "banyan", Cmd: "banyan"}, nil); err != nil {
		t.Fatal(err)
	}

	_, err := h.sessionSwitchRun(context.Background(), args("name", "gamma", "vendor", "cedar", "cmd", "cedar --model gum-5-cedar", "handoff", "none"))
	if !errors.Is(err, errConfigUnreadable) {
		t.Fatalf("switch error = %v, want the unreadable config error", err)
	}
	got, _ := st.FindSession("gamma")
	if got.Vendor != "banyan" || len(sup.stopped) != 0 || len(sup.started) != 0 {
		t.Fatalf("switch under an unreadable config re-targeted or touched the backend: %+v stop=%v start=%v", got, sup.stopped, sup.started)
	}
}

func TestFallbackSkipsADisabledVendor(t *testing.T) {
	h, _, st := newFallbackHandler(t, spentDefaultWork(), readOf("perso", 100))
	h.SetBackendEnabled(onlyCedarOff)
	createBanyanRin(t, h)
	knownVendorModels(h)
	if err := storeOf(t, h).SetFallbackModel("rin", "cedar", "gw-cedar-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.sessionCreateRun(localCtx(), args("name", "fresh", "agent", "rin")); err != nil {
		t.Fatal(err)
	}
	sess, ok := st.FindSession("fresh")
	if !ok || sess.Vendor == "cedar" || sess.ModelID == "gw-cedar-1" {
		t.Fatalf("session moved to the switched-off fallback: vendor %q model %q (found %v)", sess.Vendor, sess.ModelID, ok)
	}
}
