package host

import (
	"context"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/turn"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestRunThenReconcileHoldsDispatchLockInRunAndInReconcileBridging(t *testing.T) {
	h := newTestHub(t)
	name := "reconcile-dispatch-lock-" + turn.NewID()
	sess := state.Session{Person: authz.LocalPersonID, Name: name, ChannelID: "c1", Incarnation: name}
	if err := h.st.AddSessionInSlot(sess, nil); err != nil {
		t.Fatal(err)
	}
	var dispatchFreeDuringRun, dispatchFreeDuringBridge []bool
	h.startBridge = func(state.Session, time.Duration) error {
		dispatchFreeDuringBridge = append(dispatchFreeDuringBridge, dispatchFree(h))
		return errBridgeRefusedStart
	}
	run := func(context.Context) (contracts.Result, error) {
		dispatchFreeDuringRun = append(dispatchFreeDuringRun, dispatchFree(h))
		return contracts.Result{}, nil
	}

	if _, err := h.reconciling(t.Context(), 0, run); err != nil {
		t.Fatalf("reconciling = %v, want nil", err)
	}
	if len(dispatchFreeDuringRun) != 1 {
		t.Fatal("the command never ran: the probe did not run")
	}
	if dispatchFreeDuringRun[0] {
		t.Fatal("a command ran without holding dispatchMu: a concurrent reconcile could interleave with it")
	}
	if len(dispatchFreeDuringBridge) == 0 {
		t.Fatal("the reconcile never bridged the persisted session: the probe did not run")
	}
	for _, free := range dispatchFreeDuringBridge {
		if free {
			t.Fatal("reconcile bridged a session while no dispatch held dispatchMu: another dispatch could run during its bridging")
		}
	}
}

func dispatchFree(h *hub) bool {
	if !h.dispatchMu.TryLock() {
		return false
	}
	h.dispatchMu.Unlock()
	return true
}
