package manager

import (
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/agent"
)

func knownVendorModels(h *Handler) {
	ownedModels(h, map[string]string{"gw-banyan-opal-5": "banyan", "gw-cedar-1": "cedar"})
}

func createBanyanRin(t *testing.T, h *Handler) {
	t.Helper()
	if _, err := storeOf(t, h).Create(agent.CreateSpec{Name: "rin", Backend: "banyan"}); err != nil {
		t.Fatal(err)
	}
}

type danglingDefaultStore struct {
	*agent.Store
}

func (danglingDefaultStore) Default() (string, error) { return "ghost", nil }

func storeOf(t *testing.T, h *Handler) *agent.Store {
	t.Helper()
	store, ok := h.agents.(*agent.Store)
	if !ok {
		t.Fatalf("agents is %T, want *agent.Store", h.agents)
	}
	return store
}

func TestDefaultAgentIgnoresADanglingDefault(t *testing.T) {
	h, _, _, _, _, _ := newTestHandler(t, "")
	h.agents = danglingDefaultStore{Store: storeOf(t, h)}
	if name := h.defaultAgent(); name != "" {
		t.Fatalf("defaultAgent = %q, want the dangling default treated as absent", name)
	}
}

func TestSessionOnSpentQuotaMovesToTheFallbackModelOfAnotherVendor(t *testing.T) {
	h, fallback, st := newFallbackHandler(t, spentDefaultWork(), readOf("perso", 100))
	createBanyanRin(t, h)
	knownVendorModels(h)
	if err := storeOf(t, h).SetFallbackModel("rin", "cedar", "gw-cedar-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.sessionCreateRun(localCtx(), args("name", "fresh", "agent", "rin")); err != nil {
		t.Fatal(err)
	}
	sess, ok := st.FindSession("fresh")
	if !ok || sess.Vendor != "cedar" || sess.ModelID != "gw-cedar-1" {
		t.Fatalf("session vendor %q model %q (found %v), want cedar and gw-cedar-1", sess.Vendor, sess.ModelID, ok)
	}
	if len(fallback.notices) != 1 || fallback.notices[0].Code != contracts.CodeAccountNoQuota {
		t.Fatalf("notices = %+v, want the spent quota announced once", fallback.notices)
	}
}

func TestSessionTakesTheAgentCostCapWhenTheFlagIsAbsent(t *testing.T) {
	h, _, st := newFallbackHandler(t, readOf("perso", 10))
	createBanyanRin(t, h)
	if err := storeOf(t, h).SetSessionCostBudget("rin", 3); err != nil {
		t.Fatal(err)
	}
	if _, err := h.sessionCreateRun(localCtx(), args("name", "fresh", "agent", "rin")); err != nil {
		t.Fatal(err)
	}
	if sess, _ := st.FindSession("fresh"); sess.CostCap != 3 {
		t.Fatalf("session cost cap = %v, want the agent default 3", sess.CostCap)
	}
}

func TestSessionCostCapZeroLiftsTheAgentCostCap(t *testing.T) {
	h, _, st := newFallbackHandler(t, readOf("perso", 10))
	createBanyanRin(t, h)
	if err := storeOf(t, h).SetSessionCostBudget("rin", 3); err != nil {
		t.Fatal(err)
	}
	if _, err := h.sessionCreateRun(localCtx(), args("name", "fresh", "agent", "rin", "cost-cap", "0")); err != nil {
		t.Fatal(err)
	}
	if sess, _ := st.FindSession("fresh"); sess.CostCap != 0 {
		t.Fatalf("session cost cap = %v, want 0: an explicit --cost-cap 0 lifts the agent default", sess.CostCap)
	}
}

type unreadableDefaultStore struct {
	*agent.Store
}

func (unreadableDefaultStore) Default() (string, error) {
	return "", errors.New("default-agent is unreadable")
}

func TestDefaultAgentIgnoresAnUnreadableDefault(t *testing.T) {
	h, _, _, _, _, _ := newTestHandler(t, "")
	h.agents = unreadableDefaultStore{Store: storeOf(t, h)}
	if name := h.defaultAgent(); name != "" {
		t.Fatalf("defaultAgent = %q, want an unreadable default treated as absent", name)
	}
	if _, err := h.chooseRuntime(args("vendor", "banyan")); err != nil {
		t.Fatalf("a session without --agent refused over an unreadable default: %v", err)
	}
}

func TestAgentSetFallbackOffSkipsTheAccountBalancing(t *testing.T) {
	h, fallback, st := newFallbackHandler(t, spentDefaultWork(), readOf("perso", 10))
	if _, err := storeOf(t, h).Create(agent.CreateSpec{Name: "rin", Backend: "banyan"}); err != nil {
		t.Fatal(err)
	}
	if err := storeOf(t, h).SetAccountFallback("rin", agent.SwitchOff); err != nil {
		t.Fatal(err)
	}

	if _, err := h.sessionCreateRun(localCtx(), args("name", "fresh", "vendor", "banyan", "agent", "rin")); err != nil {
		t.Fatal(err)
	}
	sess, ok := st.FindSession("fresh")
	if !ok || sess.Account != "" {
		t.Fatalf("session account = %q (found %v), want the daemon default kept", sess.Account, ok)
	}
	if len(fallback.balanced) != 0 {
		t.Fatalf("balanced %v, want no balancing for an agent with fallback off", fallback.balanced)
	}
}

func TestDefaultAgentAccountIsUsedWhenNoAgentIsGiven(t *testing.T) {
	h, _, st := newFallbackHandler(t, readOf("work", 10), readOf("perso", 10))
	if _, err := storeOf(t, h).Create(agent.CreateSpec{Name: "rin", Backend: "banyan"}); err != nil {
		t.Fatal(err)
	}
	if err := storeOf(t, h).SetAccount("rin", "perso"); err != nil {
		t.Fatal(err)
	}
	if err := storeOf(t, h).SetDefault("rin"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.sessionCreateRun(localCtx(), args("name", "fresh", "vendor", "banyan")); err != nil {
		t.Fatal(err)
	}
	sess, ok := st.FindSession("fresh")
	if !ok || sess.Account != "perso" {
		t.Fatalf("session account = %q (found %v), want the default agent's perso", sess.Account, ok)
	}
}
