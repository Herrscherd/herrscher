package manager

import (
	"context"
	"testing"
	"time"
)

func TestTrackedConsentQuestionReleasesTheMCPSlot(t *testing.T) {
	h, _ := refreshHandler(t)
	h.mcpBudget = 2 * time.Second
	ctx, leave, err := h.enterMCP(t.Context())
	if err != nil {
		t.Fatalf("enterMCP = %v", err)
	}
	defer leave()
	otherTookSlot := false
	if !h.yieldMCPSlot(ctx, func() {
		otherCtx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_, leaveOther, err := h.enterMCP(otherCtx)
		if err != nil {
			return
		}
		otherTookSlot = true
		leaveOther()
	}) {
		t.Fatal("the operation lost its slot while it was asked")
	}
	if !otherTookSlot {
		t.Fatal("another session could not take the MCP slot while the operator was asked")
	}
}

func TestTrackedConsentReacquisitionIsBoundedByTheOperation(t *testing.T) {
	h, _ := refreshHandler(t)
	ctx, cancelOperation := context.WithCancel(t.Context())
	defer cancelOperation()
	operation, leave, err := h.enterMCP(ctx)
	if err != nil {
		t.Fatalf("enterMCP = %v", err)
	}
	defer leave()
	var holder func()
	yielded := make(chan bool, 1)
	go func() {
		yielded <- h.yieldMCPSlot(operation, func() {
			_, leaveOther, otherErr := h.enterMCP(context.Background())
			if otherErr != nil {
				return
			}
			holder = leaveOther
			cancelOperation()
		})
	}()
	select {
	case answered := <-yielded:
		if answered {
			t.Fatal("an operation that was cancelled while asked took the slot back")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("reacquiring the slot of a cancelled operation blocked")
	}
	busyCtx, cancelBusy := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancelBusy()
	if _, _, busyErr := h.enterMCP(busyCtx); busyErr == nil {
		t.Fatal("the slot was free while another session still held it")
	}
	holder()
	freeCtx, cancelFree := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancelFree()
	_, leaveFree, err := h.enterMCP(freeCtx)
	if err != nil {
		t.Fatalf("the slot was not released by its holder: %v", err)
	}
	leaveFree()
}
