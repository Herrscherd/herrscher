package host

import "testing"

func TestAnAccountCopyHoldsASessionWithoutADriver(t *testing.T) {
	table := &sessionTable{}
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
	table := &sessionTable{}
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
	table := &sessionTable{}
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
	table := &sessionTable{}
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
	table := &sessionTable{}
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
