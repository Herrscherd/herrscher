package host

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestProductionOneShotRouteDoesNotWaitForAnUnrelatedDaemonWrite(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		sessions := idleTable()
		end := sessions.persists.Begin()
		t.Cleanup(end)

		oneShot := sessions.oneShotPersists()
		started := time.Now()
		oneShot.Await(func(time.Duration) { t.Error("the handoff brief gave up on a daemon write") })
		if elapsed := time.Since(started); elapsed != 0 {
			t.Fatalf("the handoff brief waited %v for a daemon write it did not start, want none", elapsed)
		}
	})
}

func TestOneShotPersistsIsAChildOfTheDaemonTracker(t *testing.T) {
	sessions := idleTable()
	oneShot := sessions.oneShotPersists()
	t.Cleanup(oneShot.Begin())
	if sessions.persists.Pending() != 1 || oneShot == sessions.persists {
		t.Fatal("the one-shot of the handoff brief must run on a child of the daemon tracker, not on the tracker itself")
	}
}

func TestAServedOneShotKeepsTheTrackerItIsGiven(t *testing.T) {
	daemon := newPersistWrites()
	given := daemon.Child()
	desk := oneShotDesk{sessions: idleTable(), served: func() oneShotSeedRuntime {
		return oneShotSeedRuntime{asked: seedDesk(t), persists: given, messages: clitext.NewMessages()}
	}}
	if desk.runtime().persists != given {
		t.Fatal("a one-shot served by the daemon must keep the daemon's own tracker")
	}
}
