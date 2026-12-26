package host

import (
	"errors"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/bridge"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func signedOutTurn() error {
	return &bridge.TurnFailedError{Err: contracts.ErrSignedOut}
}

func TestSignInWaitNamesTheOldestSessionOfTheVendor(t *testing.T) {
	var waits signInWaits
	start := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	waits.observe(state.Session{Name: "alpha", Vendor: "claude", Account: "work"}, signedOutTurn(), start.Add(time.Minute))
	waits.observe(state.Session{Name: "zeta", Vendor: "claude", Account: "home"}, signedOutTurn(), start)
	waits.observe(state.Session{Name: "other", Vendor: "codex"}, signedOutTurn(), start.Add(-time.Hour))
	got := waits.waiting("claude")
	if got == nil || got.Session != "zeta" || got.Account != "home" {
		t.Fatalf("waiting = %+v, want the oldest session of claude", got)
	}
}

func TestSignInWaitIsAbsentWhenNoSessionWaits(t *testing.T) {
	var waits signInWaits
	waits.observe(state.Session{Name: "s", Vendor: "claude"}, errors.New("boom"), time.Now())
	if got := waits.waiting("claude"); got != nil {
		t.Fatalf("waiting = %+v after an unrelated failure, want none", got)
	}
}

func TestSignInWaitClearsWhenTheSessionRunsAgain(t *testing.T) {
	var waits signInWaits
	waits.observe(state.Session{Name: "s", Vendor: "claude"}, signedOutTurn(), time.Now())
	waits.clear("s")
	if got := waits.waiting("claude"); got != nil {
		t.Fatalf("waiting = %+v after the session opened a turn, want none", got)
	}
}

func TestSignInWaitOfANilTrackerIsAbsent(t *testing.T) {
	var waits *signInWaits
	waits.clear("s")
	waits.observe(state.Session{Name: "s", Vendor: "claude"}, signedOutTurn(), time.Now())
	if got := waits.waiting("claude"); got != nil {
		t.Fatalf("waiting = %+v on a nil tracker, want none", got)
	}
}
