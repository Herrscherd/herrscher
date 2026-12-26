package manager

import (
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/agent"
)

func createBanyanRin(t *testing.T, h *Handler) {
	t.Helper()
	if _, err := storeOf(t, h).Create(agent.CreateSpec{Name: "rin", Backend: "banyan"}); err != nil {
		t.Fatal(err)
	}
}

func storeOf(t *testing.T, h *Handler) *agent.Store {
	t.Helper()
	store, ok := h.agents.(*agent.Store)
	if !ok {
		t.Fatalf("agents is %T, want *agent.Store", h.agents)
	}
	return store
}

func TestSessionTakesTheAgentCostCapWhenTheFlagIsAbsent(t *testing.T) {
	h, _, st := forumHandler(t)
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
	h, _, st := forumHandler(t)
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

func TestSessionWithoutAnAgentRunsOverAnUnreadableDefault(t *testing.T) {
	h, _, _ := forumHandler(t)
	h.agents = unreadableDefaultStore{Store: storeOf(t, h)}
	if _, err := h.sessionCreateRun(localCtx(), args("name", "demo", "vendor", "banyan")); err != nil {
		t.Fatalf("a session without --agent refused over an unreadable default: %v", err)
	}
}
