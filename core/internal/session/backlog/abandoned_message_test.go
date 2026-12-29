package backlog

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
)

func messageItem(id, text string) Item {
	item := input(text)
	item.MessageID = id
	return item
}

func abandonedBodies(events []contracts.Event) []contracts.AbandonedEvent {
	var bodies []contracts.AbandonedEvent
	for index := range events {
		if body, ok := events[index].Body.(contracts.AbandonedEvent); ok {
			bodies = append(bodies, body)
		}
	}
	return bodies
}

func expectAbandonedMessage(t *testing.T, events []contracts.Event, messageID, text string) {
	t.Helper()
	bodies := abandonedBodies(events)
	if len(bodies) != 1 || bodies[0].MessageID != messageID || bodies[0].Text != text {
		t.Fatalf("abandoned = %+v, want one event for message %q with text %q", bodies, messageID, text)
	}
}

func TestTheAbandonedEventOfAnItemCarriesItsMessageID(t *testing.T) {
	event := messageItem("m-1", "one").abandoned()
	expectAbandonedMessage(t, []contracts.Event{event}, "m-1", "one")
}

func TestAQueuedMessageAbandonedAtTheClosingCarriesItsMessageID(t *testing.T) {
	fx := newFixture()
	mustSend(t, fx, messageItem("m-2", "queued"))
	fx.Close(t.Context())
	expectAbandonedMessage(t, fx.screen.shown, "m-2", "queued")
}

func TestAKeptTurnAbandonedAtTheClosingCarriesItsMessageID(t *testing.T) {
	fx := newFixture()
	fx.RefuseTurn(t.Context(), messageItem("m-3", "kept"), pause.Cost)
	abandon := fx.AbandonKept()
	fx.store.turns = nil
	abandon(t.Context())
	expectAbandonedMessage(t, fx.screen.shown, "m-3", "kept")
}

func TestAnEditedMessageAbandonedKeepsItsMessageIDAndItsNewText(t *testing.T) {
	fx := newFixture()
	mustSend(t, fx, messageItem("m-4", "before"))
	if err := fx.Edit(onlyMessage(t, fx).ID, "after"); err != nil {
		t.Fatalf("edit: %v", err)
	}
	fx.Close(t.Context())
	expectAbandonedMessage(t, fx.screen.shown, "m-4", "after")
}
