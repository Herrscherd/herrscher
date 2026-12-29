package backlog

import (
	"errors"
	"slices"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
	"github.com/Herrscherd/herrscher/core/internal/session/readledger"
	"github.com/Herrscherd/herrscher/core/internal/session/turnqueue"
)

func onlyMessage(t *testing.T, fx *fixture) Message {
	t.Helper()
	waiting := fx.Waiting()
	if len(waiting) != 1 {
		t.Fatalf("waiting messages %+v, want one", waiting)
	}
	return waiting[0]
}

func settledReads(persisted *[]string) *readledger.Ledger {
	return readledger.New(nil, nil, func(message string, _ []string) { *persisted = append(*persisted, message) })
}

func TestKeptMessagesAreListedBeforeTheQueue(t *testing.T) {
	fx := newFixture()
	fx.refuseFor(pause.Cost)
	fx.keepRefusedTurns(t, pause.Cost, "kept")
	queued := input("queued")
	message, isInput := queued.Event.Body.(contracts.InputEvent)
	if !isInput {
		t.Fatal("a queued message must carry an input body")
	}
	message.Origin = "salon"
	message.Attachments = []string{"a.png", "b.png"}
	queued.Event.Body = message
	mustSend(t, fx, queued)
	waiting := fx.Waiting()
	for index := range waiting {
		if waiting[index].ID == "" {
			t.Fatalf("message %+v has no identifier", waiting[index])
		}
		waiting[index].ID = ""
		if !waiting[index].Kept && waiting[index].Since.IsZero() {
			t.Fatal("a queued message does not say since when it waits")
		}
		waiting[index].Since = time.Time{}
	}
	want := []Message{
		{Author: "leo", Text: "kept", Kept: true},
		{Author: "leo", Origin: "salon", Text: "queued", Attachments: 2},
	}
	if !slices.Equal(waiting, want) {
		t.Fatalf("waiting messages %+v, want %+v", waiting, want)
	}
}

func TestAKeptTurnIsDroppedByItsIdentifier(t *testing.T) {
	fx := newFixture()
	fx.keepRefusedTurns(t, pause.Cost, "kept")
	id := onlyMessage(t, fx).ID
	if err := fx.Drop(t.Context(), id); err != nil {
		t.Fatalf("drop: %v", err)
	}
	expectTexts(t, "kept", fx.store.texts())
	expectTexts(t, "abandoned", fx.screen.texts(contracts.EventAbandoned), "kept")
	if err := fx.Drop(t.Context(), id); !errors.Is(err, turnqueue.ErrNotWaiting) {
		t.Fatalf("second drop = %v, want ErrNotWaiting", err)
	}
}

func TestADropTheStoreRefusesChangesNothing(t *testing.T) {
	for name, relaunch := range map[string]bool{"kept": false, "relaunched": true} {
		t.Run(name, func(t *testing.T) {
			fx := newFixture()
			fx.keepRefusedTurns(t, pause.Cost, "hello")
			if relaunch {
				fx.Resume()
			}
			id := onlyMessage(t, fx).ID
			fx.store.refuseDrop = true
			if err := fx.Drop(t.Context(), id); !errors.Is(err, ErrNotSaved) {
				t.Fatalf("drop = %v, want ErrNotSaved", err)
			}
			if still := onlyMessage(t, fx); still.ID != id {
				t.Fatalf("the message waits as %q, want %q", still.ID, id)
			}
			expectTexts(t, "abandoned", fx.screen.texts(contracts.EventAbandoned))
			fx.store.refuseDrop = false
			if err := fx.Drop(t.Context(), id); err != nil {
				t.Fatalf("drop once the store works: %v", err)
			}
			expectTexts(t, "abandoned", fx.screen.texts(contracts.EventAbandoned), "hello")
		})
	}
}

func TestATurnBeingRelaunchedCannotBeDropped(t *testing.T) {
	fx := newFixture()
	fx.keepRefusedTurns(t, pause.Cost, "hello")
	id := onlyMessage(t, fx).ID
	expectNext(t, fx, "hello")
	if err := fx.Drop(t.Context(), id); !errors.Is(err, turnqueue.ErrNotWaiting) {
		t.Fatalf("drop = %v, want ErrNotWaiting", err)
	}
	expectTexts(t, "kept", fx.store.texts(), "hello")
	expectTexts(t, "abandoned", fx.screen.texts(contracts.EventAbandoned))
}

func TestTheEditOfARelaunchedTurnSurvivesARestart(t *testing.T) {
	fx := newFixture()
	fx.keepRefusedTurns(t, pause.Cost, "old")
	fx.Resume()
	if err := fx.Edit(onlyMessage(t, fx).ID, "new"); err != nil {
		t.Fatalf("edit: %v", err)
	}
	expectNext(t, fx, "new")
	expectNext(t, fixtureOn(fx.store), "new")
}

func TestAnEditTheStoreRefusesChangesNothing(t *testing.T) {
	fx := newFixture()
	fx.keepRefusedTurns(t, pause.Cost, "old")
	fx.Resume()
	fx.store.refuseEdit = true
	if err := fx.Edit(onlyMessage(t, fx).ID, "new"); !errors.Is(err, ErrNotSaved) {
		t.Fatalf("edit = %v, want ErrNotSaved", err)
	}
	expectNext(t, fx, "old")
}

func TestAMessageHandedOverLeavesItsSession(t *testing.T) {
	fx, target := newFixture(), newFixture()
	var settled []string
	read := input("draft")
	read.Read = settledReads(&settled).Read("m6")
	mustSend(t, fx, read)
	if err := fx.HandOver(onlyMessage(t, fx).ID, target.Backlog, "proofread"); err != nil {
		t.Fatalf("hand over: %v", err)
	}
	expectNothing(t, fx)
	expectNext(t, target, "proofread")
	expectTexts(t, "settled reads", settled, "m6")
}

func TestAKeptTurnHandedOverIsAnOrdinaryMessageOfItsNewSession(t *testing.T) {
	fx, target := newFixture(), newFixture()
	fx.keepRefusedTurns(t, pause.DayCost, "draft")
	fx.Resume()
	if err := fx.HandOver(onlyMessage(t, fx).ID, target.Backlog, "proofread"); err != nil {
		t.Fatalf("hand over: %v", err)
	}
	expectTexts(t, "still kept by the first session", fx.store.texts())
	if moved := onlyMessage(t, target); moved.Kept {
		t.Fatal("the new session reads the message as one it kept")
	}
	if moved := expectNext(t, target, "proofread")[0]; moved.Resumed() || target.DropInterrupted(t.Context(), moved) {
		t.Fatal("the new session relaunches the message instead of running it")
	}
}

func TestAMessageThatCannotBeHandedOverStays(t *testing.T) {
	for name, test := range map[string]struct {
		prepare func(fx, target *fixture)
		want    error
	}{
		"the store cannot forget it": {func(fx, _ *fixture) { fx.store.refuseDrop = true }, ErrNotSaved},
		"the other session closed":   {func(_, target *fixture) { target.Close(t.Context()) }, turnqueue.ErrClosed},
	} {
		t.Run(name, func(t *testing.T) {
			fx, target := newFixture(), newFixture()
			fx.keepRefusedTurns(t, pause.Cost, "draft")
			fx.Resume()
			id := onlyMessage(t, fx).ID
			test.prepare(fx, target)
			if err := fx.HandOver(id, target.Backlog, "proofread"); !errors.Is(err, test.want) {
				t.Fatalf("hand over = %v, want %v", err, test.want)
			}
			if stays := onlyMessage(t, fx); stays.ID != id || stays.Text != "draft" {
				t.Fatalf("the message is now %+v, want it unchanged", stays)
			}
			if arrived := target.Waiting(); len(arrived) != 0 {
				t.Fatalf("the other session received %+v", arrived)
			}
		})
	}
}

func TestAHandedOverMessageKeepsItsMessageID(t *testing.T) {
	fx, target := newFixture(), newFixture()
	mustSend(t, fx, messageItem("m-5", "draft"))
	if err := fx.HandOver(onlyMessage(t, fx).ID, target.Backlog, "proofread"); err != nil {
		t.Fatalf("hand over: %v", err)
	}
	if moved := expectNext(t, target, "proofread")[0]; moved.MessageID != "m-5" {
		t.Fatalf("handed over message ID = %q, want m-5", moved.MessageID)
	}
}
