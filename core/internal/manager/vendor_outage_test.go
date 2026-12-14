package manager

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/state"
)

type fakeVendorOutage struct {
	down map[string]bool
}

func (f fakeVendorOutage) Down(vendor string) bool {
	return f.down[vendor]
}

func newOutageHandler(t *testing.T, down ...string) (*Handler, *state.State) {
	t.Helper()
	h, _, _, wt, _, st := newTestHandler(t, "forum")
	wt.path = t.TempDir()
	st.Home = state.HomeRef{ID: "home", Type: "forum"}
	h.validateAccount = func(_, _ string) error { return nil }
	outage := fakeVendorOutage{down: make(map[string]bool, len(down))}
	for _, vendor := range down {
		outage.down[vendor] = true
	}
	h.SetVendorOutage(outage)
	return h, st
}

func TestSessionOnAnOverloadedVendorMovesToTheFallbackModelOfAnotherVendor(t *testing.T) {
	h, st := newOutageHandler(t, "banyan")
	createBanyanRin(t, h)
	knownVendorModels(h)
	if err := setField(h.agentSetFieldRun("account-fallback", h.setFallback), "gw-cedar-1"); err != nil {
		t.Fatalf("set-fallback: %v", err)
	}
	if _, err := h.sessionCreateRun(t.Context(), args("name", "fresh", "agent", "rin")); err != nil {
		t.Fatal(err)
	}
	sess, ok := st.FindSession("fresh")
	if !ok || sess.Vendor != "cedar" || sess.ModelID != "gw-cedar-1" {
		t.Fatalf("session vendor %q model %q (found %v), want cedar and gw-cedar-1 while banyan is down", sess.Vendor, sess.ModelID, ok)
	}
}

func TestSessionOnAHealthyVendorKeepsTheAgentModel(t *testing.T) {
	h, st := newOutageHandler(t)
	createBanyanRin(t, h)
	knownVendorModels(h)
	if err := setField(h.agentSetFieldRun("account-fallback", h.setFallback), "gw-cedar-1"); err != nil {
		t.Fatalf("set-fallback: %v", err)
	}
	if _, err := h.sessionCreateRun(t.Context(), args("name", "fresh", "agent", "rin")); err != nil {
		t.Fatal(err)
	}
	sess, ok := st.FindSession("fresh")
	if !ok || sess.Vendor == "cedar" || sess.ModelID == "gw-cedar-1" {
		t.Fatalf("session vendor %q model %q (found %v), want the agent model kept while banyan is up", sess.Vendor, sess.ModelID, ok)
	}
}

func TestSessionOnAnOverloadedVendorIgnoresAFallbackOnTheSameVendor(t *testing.T) {
	h, fallback, st := newFallbackHandler(t)
	h.SetVendorOutage(fakeVendorOutage{down: map[string]bool{"banyan": true}})
	createBanyanRin(t, h)
	if err := setField(h.agentSetFieldRun("account-fallback", h.setFallback), "gum-5.6"); err != nil {
		t.Fatalf("set-fallback: %v", err)
	}
	if _, err := h.sessionCreateRun(t.Context(), args("name", "fresh", "agent", "rin")); err != nil {
		t.Fatal(err)
	}
	if sess, ok := st.FindSession("fresh"); !ok || sess.ModelID == "gum-5.6" {
		t.Fatalf("session model %q (found %v), want no switch to a model of the same overloaded vendor", sess.ModelID, ok)
	}
	for _, code := range []contracts.Code{contracts.CodeAgentFallbackDown, contracts.CodeAgentVendorDown} {
		if hasNoticeCode(fallback.notices, code) {
			t.Fatalf("notices %+v, want no fallback notice (%v) when the fallback is on the same vendor", fallback.notices, code)
		}
	}
}

func TestRemoteHostIgnoresTheLocalOutage(t *testing.T) {
	h, st := newOutageHandler(t, "banyan")
	createBanyanRin(t, h)
	knownVendorModels(h)
	if err := setField(h.agentSetFieldRun("account-fallback", h.setFallback), "gw-cedar-1"); err != nil {
		t.Fatalf("set-fallback: %v", err)
	}
	h.SetHosts(&fakeHosts{name: "box", wt: &fakeWT{path: "/srv/work/fresh-wt", scratchBase: t.TempDir()}, workspace: "/srv/work"})
	if _, err := h.sessionCreateRun(t.Context(), args("name", "fresh", "agent", "rin", "host", "box", "project", "app")); err != nil {
		t.Fatal(err)
	}
	sess, ok := st.FindSession("fresh")
	if !ok || sess.Vendor != "banyan" || sess.ModelID == "gw-cedar-1" {
		t.Fatalf("session vendor %q model %q (found %v), want the agent kept on a remote host, the local outage does not apply", sess.Vendor, sess.ModelID, ok)
	}
}

func TestVendorSwitchAnnouncesTheFallbackModel(t *testing.T) {
	h, fallback, _ := newFallbackHandler(t)
	h.SetVendorOutage(fakeVendorOutage{down: map[string]bool{"banyan": true}})
	createBanyanRin(t, h)
	knownVendorModels(h)
	if err := setField(h.agentSetFieldRun("account-fallback", h.setFallback), "gw-cedar-1"); err != nil {
		t.Fatalf("set-fallback: %v", err)
	}
	if _, err := h.sessionCreateRun(t.Context(), args("name", "fresh", "agent", "rin")); err != nil {
		t.Fatal(err)
	}
	if !hasNoticeCode(fallback.notices, contracts.CodeAgentVendorDown) {
		t.Fatalf("notices %+v, want the agent vendor-down notice when the session moves to the fallback model", fallback.notices)
	}
}

func TestFallbackOnAnotherDownVendorKeepsTheAgentModelAndSaysSo(t *testing.T) {
	h, fallback, st := newFallbackHandler(t)
	h.SetVendorOutage(fakeVendorOutage{down: map[string]bool{"banyan": true, "cedar": true}})
	createBanyanRin(t, h)
	knownVendorModels(h)
	if err := setField(h.agentSetFieldRun("account-fallback", h.setFallback), "gw-cedar-1"); err != nil {
		t.Fatalf("set-fallback: %v", err)
	}
	if _, err := h.sessionCreateRun(t.Context(), args("name", "fresh", "agent", "rin")); err != nil {
		t.Fatal(err)
	}
	sess, ok := st.FindSession("fresh")
	if !ok || sess.ModelID == "gw-cedar-1" {
		t.Fatalf("session model %q (found %v), want the agent model kept when the fallback vendor is down too", sess.ModelID, ok)
	}
	if !hasNoticeCode(fallback.notices, contracts.CodeAgentFallbackDown) {
		t.Fatalf("notices %+v, want the agent fallback-down notice", fallback.notices)
	}
}

func hasNoticeCode(notices []contracts.Notice, code contracts.Code) bool {
	for _, notice := range notices {
		if notice.Code == code {
			return true
		}
	}
	return false
}
