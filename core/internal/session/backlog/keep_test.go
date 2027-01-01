package backlog

import (
	"slices"
	"sync"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/parkedturns"
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
)

func TestKeptTurnsComeBackInOrderAfterARestart(t *testing.T) {
	first := newFixture()
	first.keepRefusedTurns(t, pause.Cost, "one", "two", "three")

	restarted := fixtureOn(first.store)
	restarted.refuseFor(pause.Cost)
	restarted.Resume()
	expectNothing(t, restarted)
	expectTexts(t, "kept turns after a restart", restarted.store.texts(), "one", "two", "three")

	restarted.refuseFor(0)
	restarted.Resume()
	for _, item := range expectNext(t, restarted, "one", "two", "three") {
		if !item.Resumed() {
			t.Fatalf("%q does not say that it comes back", eventview.Of(item.Event).Text)
		}
	}
	expectNothing(t, restarted)
}

func TestATurnBeyondTheBoundIsAbandoned(t *testing.T) {
	first := newFixture()
	first.keepRefusedTurns(t, pause.Cost, slices.Repeat([]string{"kept"}, parkedturns.Limit)...)

	restarted := fixtureOn(first.store)
	restarted.RefuseTurn(t.Context(), input("overflow"), pause.Cost)
	if kept := len(restarted.store.texts()); kept != parkedturns.Limit {
		t.Fatalf("the store keeps %d turns, want %d", kept, parkedturns.Limit)
	}
	expectTexts(t, "abandoned", restarted.screen.texts(contracts.EventAbandoned), "overflow")
}

func TestTwoSimultaneousResumesRelaunchATurnOnce(t *testing.T) {
	fx := newFixture()
	fx.keepRefusedTurns(t, pause.Cost, "hello")
	var resumes sync.WaitGroup
	for range 2 {
		resumes.Go(fx.Resume)
	}
	resumes.Wait()
	expectNext(t, fx, "hello")
	fx.Resume()
	expectNothing(t, fx)
}

func TestKeptTurnsRunBeforeTheMessagesThatArrivedLater(t *testing.T) {
	fx := newFixture()
	fx.keepRefusedTurns(t, pause.Cost, "alice", "bob")
	mustSend(t, fx, input("carol"))
	expectNext(t, fx, "alice", "bob", "carol")
}

func TestANewerMessageIsServedWhileTheBudgetHoldsAKeptTurn(t *testing.T) {
	fx := newFixture()
	fx.refuseFor(pause.Cost)
	fx.keepRefusedTurns(t, pause.Cost, "old")
	mustSend(t, fx, input("new"))
	expectNext(t, fx, "new")
	expectTexts(t, "kept", fx.store.texts(), "old")
	fx.refuseFor(0)
	expectNext(t, fx, "old")
}

func TestATurnTakenButNotAcceptedComesBackOnceAfterACrash(t *testing.T) {
	first := newFixture()
	first.keepRefusedTurns(t, pause.Cost, "hello")
	expectNext(t, first, "hello")

	restarted := fixtureOn(first.store)
	expectNext(t, restarted, "hello")
	restarted.Resume()
	expectNothing(t, restarted)
}

func TestAnAcceptedTurnDoesNotComeBack(t *testing.T) {
	first := newFixture()
	first.keepRefusedTurns(t, pause.Cost, "hello")
	if !first.Accept(t.Context(), expectNext(t, first, "hello")[0]) {
		t.Fatal("the turn is not accepted")
	}
	expectNothing(t, fixtureOn(first.store))
}

func TestATurnTheStoreCannotForgetWaitsForTheNextResume(t *testing.T) {
	fx := newFixture()
	fx.keepRefusedTurns(t, pause.DayCost, "hello")
	item := expectNext(t, fx, "hello")[0]

	fx.store.refuseDrop = true
	if fx.Accept(t.Context(), item) {
		t.Fatal("a turn still kept by the store is accepted, it would run twice")
	}
	if got := fx.screen.texts(contracts.EventStatus); got[len(got)-1] != english(clitext.TurnParkStoreFailed, nil) {
		t.Fatalf("last status is %q, want the store failure", got[len(got)-1])
	}
	for range 3 {
		if fx.ResumableAfter(pause.DayCost) {
			t.Fatal("a held turn is offered to the next day")
		}
		expectNothing(t, fx)
	}

	fx.store.refuseDrop = false
	fx.Resume()
	if retried := expectNext(t, fx, "hello")[0]; retried.keptID != item.keptID {
		t.Fatalf("the turn comes back as %q, want %q", retried.keptID, item.keptID)
	}
}

func TestADayCapAsksForTheNextDay(t *testing.T) {
	fx := newFixture()
	fx.keepRefusedTurns(t, pause.Cost, "cost")
	if asked := fx.dayCaps.Load(); asked != 0 {
		t.Fatalf("a session cap asked for the next day %d times", asked)
	}
	fx.keepRefusedTurns(t, pause.DayCost, "day")
	if asked := fx.dayCaps.Load(); asked != 1 {
		t.Fatalf("a day cap asked for the next day %d times, want once", asked)
	}
	fx.refuseFor(pause.DayCost)
	fx.Resume()
	if asked := fx.dayCaps.Load(); asked != 2 {
		t.Fatalf("a day cap that still holds asked for the next day %d times, want twice", asked)
	}
}

func TestABudgetRaisedWhileATurnIsBeingKeptRelaunchesItOnce(t *testing.T) {
	fx := newFixture()
	resumed := make(chan struct{})
	fx.store.added = func() {
		go func() {
			defer close(resumed)
			fx.Resume()
		}()
	}
	fx.keepRefusedTurns(t, pause.Cost, "hello")
	<-resumed
	fx.Resume()
	if waiting := fx.Len(); waiting != 1 {
		t.Fatalf("the kept turn waits %d times, want once", waiting)
	}
}

func TestARefusedTurnReadsTheSentenceOfItsRefusal(t *testing.T) {
	costParams := clitext.Params{clitext.ParamReason: english(clitext.PauseReasonCost, nil)}
	stillStored := Seed{Task: "task", TurnID: "turn"}.item()
	stillStored.keptID = "kept"
	for name, refused := range map[string]struct {
		item      Item
		reason    pause.Reason
		sentence  string
		abandoned []string
	}{
		"kept until the cost cap is raised": {input("hello"), pause.Cost, english(clitext.TurnBudgetRefusedParked, costParams), nil},
		"kept until the day cap frees":      {input("hello"), pause.DayCost, english(clitext.TurnBudgetRefusedParkedDay, nil), nil},
		"not kept":                          {Seed{Task: "task", TurnID: "turn"}.item(), pause.Cost, english(clitext.TurnBudgetRefused, costParams), []string{"task"}},
		"stays in the store":                {stillStored, pause.Cost, english(clitext.TurnParkStoreFailed, nil), nil},
	} {
		t.Run(name, func(t *testing.T) {
			fx := fixtureOn(&memoryStore{refuseDrop: true})
			fx.RefuseTurn(t.Context(), refused.item, refused.reason)
			expectTexts(t, "status", fx.screen.texts(contracts.EventStatus), refused.sentence)
			expectTexts(t, "abandoned", fx.screen.texts(contracts.EventAbandoned), refused.abandoned...)
		})
	}
}
