package manager

import (
	"context"
	"testing"
	"time"
)

func TestTrackedConsentQuestionReleasesTheMCPSlot(t *testing.T) {
	h, _ := refreshHandler(t)
	h.mcpBudget = 2 * time.Second
	h.SetTrackedConsent(func(_ context.Context, _, _ string, ask bool) bool {
		if !ask {
			return true
		}
		otherCtx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_, leave, err := h.enterMCP(otherCtx)
		if err != nil {
			return false
		}
		leave()
		return true
	})
	ctx, leave, err := h.enterMCP(t.Context())
	if err != nil {
		t.Fatalf("enterMCP = %v", err)
	}
	defer leave()
	if !h.askTrackedConsent(ctx, "s1", ".mcp.json", true) {
		t.Fatal("another session could not take the MCP slot while the operator was asked")
	}
}

func TestTrackedConsentReacquisitionIsBoundedByTheOperation(t *testing.T) {
	h, _ := refreshHandler(t)
	var holder func()
	ctx, cancelOperation := context.WithCancel(t.Context())
	defer cancelOperation()
	h.SetTrackedConsent(func(_ context.Context, _, _ string, ask bool) bool {
		if !ask {
			return true
		}
		_, leaveOther, err := h.enterMCP(context.Background())
		if err != nil {
			return false
		}
		holder = leaveOther
		cancelOperation()
		return true
	})
	operation, leave, err := h.enterMCP(ctx)
	if err != nil {
		t.Fatalf("enterMCP = %v", err)
	}
	if h.askTrackedConsent(operation, "s1", ".mcp.json", true) {
		t.Fatal("a question answered after the operation ended took the slot back")
	}
	released := make(chan struct{})
	go func() {
		leave()
		close(released)
	}()
	select {
	case <-released:
	case <-time.After(2 * time.Second):
		t.Fatal("leaving an operation that lost its slot blocked")
	}
	busyCtx, cancelBusy := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancelBusy()
	if _, _, err := h.enterMCP(busyCtx); err == nil {
		t.Fatal("the slot was free while another session still held it")
	}
	holder()
	freeCtx, cancelFree := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancelFree()
	if _, leaveFree, err := h.enterMCP(freeCtx); err != nil {
		t.Fatalf("the slot was not released by its holder: %v", err)
	} else {
		leaveFree()
	}
}
