package signinwait_test

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/session/signinwait"
)

func TestAHeldTurnWaitsForItsFirstServerUntilItIsReleased(t *testing.T) {
	holds := signinwait.NewHolds()
	holds.Hold("s1", []string{"agenda", "cedar"})
	if server, held := holds.WaitingFor("s1"); !held || server != "agenda" {
		t.Fatalf("WaitingFor = %q, %t, want agenda held", server, held)
	}
	holds.Release("s1")
	if _, held := holds.WaitingFor("s1"); held {
		t.Fatal("the released turn is still held")
	}
}

func TestRefreshFollowsTheServersLeftAndNeverHoldsAnUnheldTurn(t *testing.T) {
	holds := signinwait.NewHolds()
	holds.Refresh("s1", []string{"agenda"})
	if _, held := holds.WaitingFor("s1"); held {
		t.Fatal("Refresh held a turn that was never held")
	}
	holds.Hold("s1", []string{"agenda", "cedar"})
	holds.Refresh("s1", []string{"cedar"})
	if server, _ := holds.WaitingFor("s1"); server != "cedar" {
		t.Fatalf("first server after Refresh = %q, want cedar", server)
	}
	holds.Refresh("s1", nil)
	if _, held := holds.WaitingFor("s1"); held {
		t.Fatal("the turn is still held once no server is left")
	}
}

func TestAHeldTurnOfAnotherSessionIsLeftAlone(t *testing.T) {
	holds := signinwait.NewHolds()
	holds.Hold("s1", []string{"agenda"})
	holds.Hold("s2", []string{"cedar"})
	holds.Release("s2")
	if server, held := holds.WaitingFor("s1"); !held || server != "agenda" {
		t.Fatalf("s1 = %q, %t, want agenda held", server, held)
	}
}
