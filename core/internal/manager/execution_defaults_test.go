package manager

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestSessionTakesTheDaemonCostDefaultWhenNoAgentCapIsSet(t *testing.T) {
	h, _, st := newFallbackHandler(t, readOf("perso", 10))
	createBanyanRin(t, h)
	if err := st.SetExecutionDefaults(state.ExecutionDefaults{ApprovalWait: state.DefaultApprovalWait, SessionCost: 4}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.sessionCreateRun(localCtx(), args("name", "fresh", "agent", "rin")); err != nil {
		t.Fatal(err)
	}
	if sess, _ := st.FindSession("fresh"); sess.CostCap != 4 {
		t.Fatalf("session cost cap = %v, want the daemon default 4", sess.CostCap)
	}
}

func TestSessionAgentCostCapOutranksTheDaemonDefault(t *testing.T) {
	h, _, st := newFallbackHandler(t, readOf("perso", 10))
	createBanyanRin(t, h)
	if err := st.SetExecutionDefaults(state.ExecutionDefaults{ApprovalWait: state.DefaultApprovalWait, SessionCost: 4}); err != nil {
		t.Fatal(err)
	}
	if err := h.agents.SetSessionCostBudget("rin", 3); err != nil {
		t.Fatal(err)
	}
	if _, err := h.sessionCreateRun(localCtx(), args("name", "fresh", "agent", "rin")); err != nil {
		t.Fatal(err)
	}
	if sess, _ := st.FindSession("fresh"); sess.CostCap != 3 {
		t.Fatalf("session cost cap = %v, want the agent cap 3", sess.CostCap)
	}
}

func TestSessionTakesTheDaemonApprovalModeWhenNoneIsGiven(t *testing.T) {
	h, _, st := newFallbackHandler(t, readOf("perso", 10))
	createBanyanRin(t, h)
	if err := st.SetExecutionDefaults(state.ExecutionDefaults{ApprovalWait: state.DefaultApprovalWait, Mode: "accept-edits"}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.sessionCreateRun(localCtx(), args("name", "fresh", "agent", "rin")); err != nil {
		t.Fatal(err)
	}
	if sess, _ := st.FindSession("fresh"); sess.Approvals != "accept-edits" {
		t.Fatalf("approvals = %q, want the daemon default accept-edits", sess.Approvals)
	}
}

func TestSessionExplicitZeroCostCapMeansNoCapAndOutranksTheDaemonDefault(t *testing.T) {
	h, _, st := newFallbackHandler(t, readOf("perso", 10))
	createBanyanRin(t, h)
	if err := st.SetExecutionDefaults(state.ExecutionDefaults{ApprovalWait: state.DefaultApprovalWait, SessionCost: 4}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.sessionCreateRun(localCtx(), args("name", "fresh", "agent", "rin", "cost-cap", "0")); err != nil {
		t.Fatal(err)
	}
	if sess, _ := st.FindSession("fresh"); sess.CostCap != 0 {
		t.Fatalf("session cost cap = %v, want no cap (0) given explicitly", sess.CostCap)
	}
}
