package live

import (
	"strconv"
	"sync"
	"testing"
)

func TestAnAccountCopyHoldsASessionWithoutADriver(t *testing.T) {
	table := &Table{}
	release, claimed := table.ClaimTurnSlot("s1")
	if !claimed {
		t.Fatal("the copy could not take the session")
	}
	if _, started := table.BeginStart("s1"); started {
		t.Fatal("a resume started the session while its account copy held it")
	}
	release()
	stop, started := table.BeginStart("s1")
	if !started {
		t.Fatal("a resume after the copy was released was refused")
	}
	stop()
}

func TestAFailedCopyReleasesTheSessionForTheNextStart(t *testing.T) {
	table := &Table{}
	release, claimed := table.ClaimTurnSlot("s1")
	if !claimed {
		t.Fatal("the copy could not take the session")
	}
	release()
	stop, started := table.BeginStart("s1")
	if !started {
		t.Fatal("a resume after a failed copy was refused: the release did not free the session")
	}
	stop()
}

func TestAStartInProgressRefusesAClaimUntilItEnds(t *testing.T) {
	table := &Table{}
	stop, started := table.BeginStart("s1")
	if !started {
		t.Fatal("the start could not begin")
	}
	if _, claimed := table.ClaimTurnSlot("s1"); claimed {
		t.Fatal("a switch or an account change took the session while it was starting")
	}
	stop()
	release, claimed := table.ClaimTurnSlot("s1")
	if !claimed {
		t.Fatal("the claim was refused after the start ended")
	}
	release()
}

func TestASecondStartIsRefusedWhileOneRuns(t *testing.T) {
	table := &Table{}
	stop, started := table.BeginStart("s1")
	if !started {
		t.Fatal("the first start could not begin")
	}
	if _, second := table.BeginStart("s1"); second {
		t.Fatal("two starts of the same session ran together")
	}
	stop()
}

func TestAClaimDoesNotHoldAnotherSession(t *testing.T) {
	table := &Table{}
	release, claimed := table.ClaimTurnSlot("s1")
	if !claimed {
		t.Fatal("the copy could not take s1")
	}
	defer release()
	stop, started := table.BeginStart("s2")
	if !started {
		t.Fatal("a claim on s1 refused a start of s2")
	}
	stop()
}

func TestAClaimOfARunningSessionHoldsItsTurns(t *testing.T) {
	table := &Table{}
	fx := newFixture("s1", plain)
	table.Register(fx.Session)
	release, claimed := table.ClaimTurnSlot("s1")
	if !claimed {
		t.Fatal("an idle session could not be claimed")
	}
	if _, idle := fx.Engine.Claim(); idle {
		t.Fatal("a turn could start while the session was claimed")
	}
	release()
	again, idle := fx.Engine.Claim()
	if !idle {
		t.Fatal("the released session still holds its turns")
	}
	defer again()
	if _, claimed = table.ClaimTurnSlot("s1"); claimed {
		t.Fatal("a session was claimed during its turn")
	}
	if _, started := table.BeginStart("s1"); !started {
		t.Fatal("a refused claim still holds the start of the session")
	}
}

func TestOnlyASessionWithNothingToDoIsClaimedAsIdle(t *testing.T) {
	table := &Table{}
	release, idle := table.ClaimIdle("s1")
	if !idle {
		t.Fatal("a session that does not run is not idle")
	}
	release()
	fx := newFixture("s1", plain)
	table.Register(fx.Session)
	if release, idle = table.ClaimIdle("s1"); !idle {
		t.Fatal("a session with nothing to do is not idle")
	}
	release()
	if !table.Seed("s1", "relis") {
		t.Fatal("the task was not taken")
	}
	if _, idle = table.ClaimIdle("s1"); idle {
		t.Fatal("a session with a waiting task was claimed as idle")
	}
}

func TestSessionsAreHeldAndFreedAtTheSameTime(t *testing.T) {
	table := &Table{}
	var wg sync.WaitGroup
	for index := range 16 {
		name := strconv.Itoa(index)
		for _, hold := range []func(string) (func(), bool){table.ClaimTurnSlot, table.BeginStart} {
			wg.Go(func() {
				if free, held := hold(name); held {
					free()
				}
			})
		}
	}
	wg.Wait()
	for index := range 16 {
		if _, held := table.ClaimTurnSlot(strconv.Itoa(index)); !held {
			t.Fatalf("session %d is still held", index)
		}
	}
}
