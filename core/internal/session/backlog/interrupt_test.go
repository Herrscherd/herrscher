package backlog

import (
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/parkedturns"
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
)

func interruptedSentence(author, text string) string {
	return english(clitext.TurnParkInterrupted, clitext.Params{clitext.ParamAuthor: author, clitext.ParamExcerpt: text})
}

func TestAnInterruptionDropsKeptTurnsAndLeavesOrdinaryMessages(t *testing.T) {
	fx := newFixture()
	fx.keepRefusedTurns(t, pause.Cost, "relaunched")
	fx.Resume()
	fx.refuseFor(pause.Cost)
	fx.keepRefusedTurns(t, pause.Cost, "still kept")
	mustSend(t, fx, input("plain"))

	fx.Interrupt()
	select {
	case <-fx.Dropped():
	default:
		t.Fatal("nothing says that turns were dropped")
	}
	refusals := len(fx.screen.texts(contracts.EventStatus))
	fx.FlushDropped(t.Context())
	expectTexts(t, "abandoned", fx.screen.texts(contracts.EventAbandoned), "still kept", "relaunched")
	expectTexts(t, "status", fx.screen.texts(contracts.EventStatus)[refusals:], interruptedSentence("leo", "still kept"), interruptedSentence("leo", "relaunched"))
	expectTexts(t, "kept", fx.store.texts())
	fx.refuseFor(0)
	expectNext(t, fx, "plain")
	expectNothing(t, fx)
}

func TestARelaunchedTurnAlreadyTakenIsDroppedOnlyByAnInterruption(t *testing.T) {
	fx := newFixture()
	fx.keepRefusedTurns(t, pause.Cost, "old")
	item := expectNext(t, fx, "old")[0]
	if fx.DropInterrupted(t.Context(), item) {
		t.Fatal("a turn nobody interrupted is dropped")
	}
	fx.Interrupt()
	if !fx.DropInterrupted(t.Context(), item) {
		t.Fatal("an interrupted turn would run")
	}
	if fx.DropInterrupted(t.Context(), input("plain")) {
		t.Fatal("a message that was never kept is dropped")
	}
	expectTexts(t, "kept", fx.store.texts())
}

func TestCancellingGivesUpOnlyTheMessagesThatWaited(t *testing.T) {
	fx := newFixture()
	mustSend(t, fx, input("before"), HandedOver("task", "turn", Handoff{}))
	fx.CancelWaiting()
	mustSend(t, fx, input("after"))
	var dropped []string
	for _, item := range expectNext(t, fx, "before", "task", "after") {
		if fx.DropInterrupted(t.Context(), item) {
			dropped = append(dropped, eventview.Of(item.Event).Text)
		}
	}
	expectTexts(t, "dropped", dropped, "before")
	expectTexts(t, "abandoned", fx.screen.texts(contracts.EventAbandoned), "before")
}

func TestAnInterruptedTurnTheStoreCannotForgetDoesNotComeBack(t *testing.T) {
	fx := newFixture()
	fx.keepRefusedTurns(t, pause.Cost, "hello")
	fx.store.refuseDrop = true
	fx.Interrupt()
	expectTexts(t, "kept while the store fails", fx.store.texts(), "hello")
	expectNothing(t, fx)
	if waiting := fx.Waiting(); len(waiting) != 0 {
		t.Fatalf("waiting messages %+v, want none", waiting)
	}

	fx.store.refuseDrop = false
	fx.Resume()
	expectTexts(t, "kept once the store works", fx.store.texts())
	expectNothing(t, fixtureOn(fx.store))
}

func TestEveryDroppedTurnIsTold(t *testing.T) {
	const rounds = 3
	fx := newFixture()
	texts := slices.Repeat([]string{"kept"}, parkedturns.Limit)
	for range rounds {
		fx.keepRefusedTurns(t, pause.Cost, texts...)
		fx.Interrupt()
	}
	fx.FlushDropped(t.Context())
	if told := len(fx.screen.texts(contracts.EventAbandoned)); told != rounds*parkedturns.Limit {
		t.Fatalf("%d dropped turns are told, want %d", told, rounds*parkedturns.Limit)
	}
}

func TestADroppedTurnIsQuotedOnOneShortLine(t *testing.T) {
	long := strings.Repeat("é", excerptRunes+1)
	for text, want := range map[string]string{
		"two\n  words": "two words",
		long:           strings.Repeat("é", excerptRunes) + "...",
	} {
		if got := excerpt(text); got != want {
			t.Fatalf("excerpt of %q is %q, want %q", text, got, want)
		}
	}
}
