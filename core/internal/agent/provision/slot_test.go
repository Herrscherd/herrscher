package provision

import (
	"context"
	"testing"
	"time"
)

func TestTrackedConsentQuestionReleasesTheMCPSlot(t *testing.T) {
	desk := New(Needs{Budget: 2 * time.Second})
	ctx, leave, err := desk.enter(t.Context())
	if err != nil {
		t.Fatalf("enter = %v", err)
	}
	defer leave()
	otherTookSlot := false
	if !yieldSlot(ctx, func() {
		otherCtx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_, leaveOther, err := desk.enter(otherCtx)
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
	desk := New(Needs{})
	ctx, cancelOperation := context.WithCancel(t.Context())
	defer cancelOperation()
	operation, leave, err := desk.enter(ctx)
	if err != nil {
		t.Fatalf("enter = %v", err)
	}
	defer leave()
	var holder func()
	yielded := make(chan bool, 1)
	go func() {
		yielded <- yieldSlot(operation, func() {
			_, leaveOther, otherErr := desk.enter(context.Background())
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
	if _, _, busyErr := desk.enter(busyCtx); busyErr == nil {
		t.Fatal("the slot was free while another session still held it")
	}
	holder()
	freeCtx, cancelFree := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancelFree()
	_, leaveFree, err := desk.enter(freeCtx)
	if err != nil {
		t.Fatalf("the slot was not released by its holder: %v", err)
	}
	leaveFree()
}
