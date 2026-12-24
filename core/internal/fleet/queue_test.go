package fleet_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func awaitWaiting(t *testing.T, placement *fleet.Placement, want int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), longWait)
	defer cancel()
	tick := time.NewTicker(quickPoll)
	defer tick.Stop()
	for placement.Waiting(hostName) != want {
		select {
		case <-tick.C:
		case <-ctx.Done():
			t.Fatalf("%d sessions wait for %s, want %d", placement.Waiting(hostName), hostName, want)
		}
	}
}

func admitLater(t *testing.T, placement *fleet.Placement, reserve fleet.Reserve) <-chan error {
	t.Helper()
	answered := make(chan error, 1)
	go func() { answered <- placement.AdmitOrWait(t.Context(), hostName, reserve) }()
	return answered
}

func TestAWaitingSessionStartsWhenAPlaceFrees(t *testing.T) {
	store := newStore(t, queued(hostName, 1))
	occupy(t, store, "run-a", hostName)
	placement := placementOn(store, nil)
	answered := admitLater(t, placement, placeIn(store))
	awaitWaiting(t, placement, 1)
	if _, err := store.RemoveSession("run-a"); err != nil {
		t.Fatal(err)
	}
	if err := <-answered; err != nil {
		t.Fatalf("a waiting session must start once a place frees, got %v", err)
	}
	if left := placement.Waiting(hostName); left != 0 {
		t.Fatalf("an admitted session must leave the queue, %d still wait", left)
	}
}

func TestWaitingSessionsAreAdmittedInArrivalOrder(t *testing.T) {
	store := newStore(t, queued(hostName, 1))
	occupy(t, store, "run-a", hostName)
	placement := placementOn(store, nil)
	var held *state.HostSlot
	first := admitLater(t, placement, func(host fleet.Host) error {
		slot, err := store.ReserveHostSlot(host.Name, host.MaxSessions)
		if err == nil {
			held = slot
		}
		return err
	})
	awaitWaiting(t, placement, 1)
	second := admitLater(t, placement, placeIn(store))
	awaitWaiting(t, placement, 2)
	if _, err := store.RemoveSession("run-a"); err != nil {
		t.Fatal(err)
	}
	if err := <-first; err != nil {
		t.Fatalf("the first session to wait must get the freed place, got %v", err)
	}
	select {
	case err := <-second:
		t.Fatalf("the second session must not take the place that the first one holds, got %v", err)
	case <-time.After(shortWait):
	}
	held.Release()
	if err := <-second; err != nil {
		t.Fatalf("the second session must get the place once it is released, got %v", err)
	}
}

func TestAWaitEndsAtItsLimitWithTheLastAttempt(t *testing.T) {
	store := newStore(t, queued(hostName, 1))
	occupy(t, store, "run-a", hostName)
	err := placementOn(store, waitingFor(shortWait)).AdmitOrWait(t.Context(), hostName, placeIn(store))
	if !errors.Is(err, fleet.ErrWaitLimit) || !errors.Is(err, fleet.ErrFull) {
		t.Fatalf("a host that stays full must end the wait with the limit and the cause, got %v", err)
	}
}

func TestAWaitOutlastsAnUnreachableHostUntilItsLimit(t *testing.T) {
	store := newStore(t, queued(hostName, 1))
	placement := placementOn(store, func(needs *fleet.PlacementNeeds) {
		needs.Verify, needs.WaitLimit = sshCutOff, time.Second
	})
	err := placement.AdmitOrWait(t.Context(), hostName, placeIn(store))
	if !errors.Is(err, fleet.ErrWaitLimit) || !errors.Is(err, fleet.ErrUnreachable) {
		t.Fatalf("an unreachable host must be tried until the limit, got %v", err)
	}
}

func TestAWaitEndsAtItsLimitWhenTheBinaryCheckHangs(t *testing.T) {
	store := newStore(t, queued(hostName, 1))
	placement := placementOn(store, func(needs *fleet.PlacementNeeds) {
		needs.Verify, needs.WaitLimit, needs.Poll = hangs, shortWait, neverWait
	})
	ctx, cancel := context.WithTimeout(t.Context(), longWait)
	defer cancel()
	err := placement.AdmitOrWait(ctx, hostName, placeIn(store))
	if !errors.Is(err, fleet.ErrWaitLimit) || errors.Is(err, fleet.ErrFull) {
		t.Fatalf("a binary check that hangs must end the wait at its limit, got %v", err)
	}
}

func TestAWaitEndsWithItsContext(t *testing.T) {
	store := newStore(t, queued(hostName, 1))
	occupy(t, store, "run-a", hostName)
	ctx, cancel := context.WithTimeout(t.Context(), shortWait)
	defer cancel()
	err := placementOn(store, nil).AdmitOrWait(ctx, hostName, placeIn(store))
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("a cancelled session must stop waiting, got %v", err)
	}
}

func TestAWaitCancelledBeforeItsTurnDoesNotCallTheHostFull(t *testing.T) {
	store := newStore(t, queued(hostName, 1))
	occupy(t, store, "run-a", hostName)
	placement := placementOn(store, nil)
	first := admitLater(t, placement, placeIn(store))
	awaitWaiting(t, placement, 1)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	err := placement.AdmitOrWait(ctx, hostName, placeIn(store))
	if !errors.Is(err, context.Canceled) || errors.Is(err, fleet.ErrFull) {
		t.Fatalf("a session that never had its turn must end with the cancellation alone, got %v", err)
	}
	if _, err := store.RemoveSession("run-a"); err != nil {
		t.Fatal(err)
	}
	if err := <-first; err != nil {
		t.Fatal(err)
	}
}
