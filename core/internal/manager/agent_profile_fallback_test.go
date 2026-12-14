package manager

import (
	"errors"
	"strconv"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/agent"
)

func knownVendorModels(h *Handler) {
	owner := map[string]string{"gw-banyan-opal-5": "banyan", "gw-cedar-1": "cedar"}
	h.SetModelOwner(func(modelID string) (string, error) {
		vendor, ok := owner[modelID]
		if !ok {
			return "", errors.New("unknown model " + strconv.Quote(modelID))
		}
		return vendor, nil
	})
	ownedModels(h, owner)
}

func createBanyanRin(t *testing.T, h *Handler) {
	t.Helper()
	if _, err := h.agents.Create(agent.CreateSpec{Name: "rin", Backend: "banyan"}); err != nil {
		t.Fatal(err)
	}
}

func TestAgentFallbackModelOfAnotherVendorIsStoredWithItsVendor(t *testing.T) {
	h, _, _, _, _, _ := newTestHandler(t, "")
	createRin(t, h)
	knownVendorModels(h)
	if err := setField(h.agentSetFieldRun("account-fallback", h.setFallback), "gw-cedar-1"); err != nil {
		t.Fatalf("set-fallback to a model of another vendor: %v", err)
	}
	got := showProfile(t, h, "rin")
	if got.FallbackModel != "gw-cedar-1" || got.FallbackVendor != "cedar" {
		t.Fatalf("fallback = model %q vendor %q, want gw-cedar-1 on cedar", got.FallbackModel, got.FallbackVendor)
	}
}

func TestAgentFallbackModelUnknownToEveryVendorIsRefused(t *testing.T) {
	h, _, _, _, _, _ := newTestHandler(t, "")
	createRin(t, h)
	knownVendorModels(h)
	if err := setField(h.agentSetFieldRun("account-fallback", h.setFallback), "gw-nowhere-9"); err == nil {
		t.Fatal("set-fallback to a model no installed vendor has: want refusal")
	}
	got := showProfile(t, h, "rin")
	if got.FallbackModel != "" || got.FallbackVendor != "" {
		t.Fatalf("fallback after a refusal = model %q vendor %q, want nothing written", got.FallbackModel, got.FallbackVendor)
	}
}

func TestAgentFallbackOffClearsTheVendorToo(t *testing.T) {
	h, _, _, _, _, _ := newTestHandler(t, "")
	createRin(t, h)
	knownVendorModels(h)
	run := h.agentSetFieldRun("account-fallback", h.setFallback)
	if err := setField(run, "gw-cedar-1"); err != nil {
		t.Fatal(err)
	}
	if err := setField(run, "inherit"); err != nil {
		t.Fatalf("set-fallback inherit: %v", err)
	}
	got := showProfile(t, h, "rin")
	if got.FallbackModel != "" || got.FallbackVendor != "" {
		t.Fatalf("after inherit: model %q vendor %q, want both cleared", got.FallbackModel, got.FallbackVendor)
	}
}

func TestAgentFallbackModelWithoutAValidatorKeepsTheAgentVendor(t *testing.T) {
	h, _, _, _, _, _ := newTestHandler(t, "")
	createBanyanRin(t, h)
	if err := setField(h.agentSetFieldRun("account-fallback", h.setFallback), "gum-5.6"); err != nil {
		t.Fatal(err)
	}
	got := showProfile(t, h, "rin")
	if got.FallbackModel != "gum-5.6" || got.FallbackVendor != "" {
		t.Fatalf("fallback = model %q vendor %q, want gum-5.6 with the agent vendor", got.FallbackModel, got.FallbackVendor)
	}
}
