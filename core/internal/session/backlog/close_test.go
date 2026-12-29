package backlog

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/exchange"
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
	"github.com/Herrscherd/herrscher/core/internal/session/turnqueue"
	"github.com/Herrscherd/herrscher/core/localized"
)

func expectClosed(t *testing.T, err error) {
	t.Helper()
	if !errors.Is(err, turnqueue.ErrClosed) {
		t.Fatalf("refusal = %v, want ErrClosed", err)
	}
	keyed, ok := errors.AsType[localized.SentinelError](err)
	if !ok || keyed.Key() != clitext.HostFaultQueueClosed {
		t.Fatalf("refusal %v carries no key %q", err, clitext.HostFaultQueueClosed)
	}
}

func TestClosingAbandonsWhatWaitsAndWhatArrives(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fx := configuredFixture(&memoryStore{}, func(needs *Needs) { needs.Capacity = 1 })
		mustSend(t, fx, input("first"))
		blocked := make(chan error, 1)
		go func() { blocked <- fx.Send(input("blocked")) }()
		synctest.Wait()
		fx.Close(t.Context())
		expectClosed(t, <-blocked)
		expectClosed(t, fx.Send(input("late")))
		expectTexts(t, "abandoned at the closing", fx.screen.texts(contracts.EventAbandoned), "first")
		expectTexts(t, "refused", fx.screen.announced(contracts.EventAbandoned), "blocked", "late")
	})
}

func TestClosingLeavesKeptTurnsAndReadMessagesForTheRestart(t *testing.T) {
	fx := newFixture()
	fx.keepRefusedTurns(t, pause.Cost, "kept")
	fx.Resume()
	var settled []string
	read := input("read in a salon")
	read.Read = settledReads(&settled).Read("m6")
	mustSend(t, fx, read)
	fx.Close(t.Context())
	expectClosed(t, fx.Submit(t.Context(), read))
	expectTexts(t, "abandoned", fx.screen.texts(contracts.EventAbandoned))
	expectTexts(t, "settled reads", settled)
	expectNext(t, fixtureOn(fx.store), "kept")
}

func TestClosingForGoodAbandonsTheReadMessagesUnlessTakenBack(t *testing.T) {
	for name, test := range map[string]struct {
		takenBack bool
		abandoned []string
	}{
		"closed for good": {false, []string{"queued", "taken"}},
		"taken back":      {true, nil},
	} {
		t.Run(name, func(t *testing.T) {
			fx := newFixture()
			var settled []string
			reads := settledReads(&settled)
			queued, taken := input("queued"), input("taken")
			queued.Read, taken.Read = reads.Read("m6"), reads.Read("m7")
			mustSend(t, fx, queued)
			takeBack := fx.CloseForGood()
			if test.takenBack {
				takeBack()
			}
			fx.Close(t.Context())
			fx.Unstarted(t.Context(), taken)
			expectTexts(t, "abandoned", fx.screen.texts(contracts.EventAbandoned), test.abandoned...)
		})
	}
}

func TestAKeptTurnTheStopCaughtBeforeItsStartStaysKept(t *testing.T) {
	fx := newFixture()
	fx.keepRefusedTurns(t, pause.Cost, "hello")
	item := expectNext(t, fx, "hello")[0]
	stopping, stop := context.WithCancel(t.Context())
	stop()
	fx.Unstarted(stopping, item)
	expectTexts(t, "abandoned", fx.screen.texts(contracts.EventAbandoned))
	expectTexts(t, "kept", fx.store.texts(), "hello")
}

func TestTheKeptTurnsOfAClosedSessionAreAbandoned(t *testing.T) {
	fx := newFixture()
	fx.keepRefusedTurns(t, pause.Cost, "one", "two")
	abandon := fx.AbandonKept()
	fx.store.turns = nil
	abandon(t.Context())
	expectTexts(t, "abandoned", fx.screen.texts(contracts.EventAbandoned), "one", "two")
}

func TestAMessageFromASessionIsAbandonedOnTheScreensOnly(t *testing.T) {
	fx := newFixture()
	item := HandedOver("report", "turn", Handoff{Exchange: exchange.Exchange{From: "worker", Genre: exchange.Report}})
	fx.Abandon(t.Context(), item)
	expectTexts(t, "shown to everyone", fx.screen.texts(contracts.EventAbandoned))
	expectTexts(t, "published", fx.screen.announced(contracts.EventAbandoned), "report")
}

func TestOnlyAMessageIsAnnouncedAsRefused(t *testing.T) {
	fx := newFixture()
	pick := input("pick")
	pick.Event.Body = contracts.PickEvent{}
	fx.Refuse(pick)
	fx.Refuse(input("message"))
	expectTexts(t, "refused", fx.screen.announced(contracts.EventAbandoned), "message")
}
