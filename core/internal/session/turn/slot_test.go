package turn

import (
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/eventwire"
)

func TestOnlyAnOpenTurnHasAnActivity(t *testing.T) {
	turns := newSlot()
	turns.note(contracts.Event{T: eventwire.EventStatus, Text: "hors d'un tour"})
	if got, busy := turns.lastActivity(); busy {
		t.Fatalf("activity = %q outside a turn, want none", got)
	}
	turns.open(time.Now())
	turns.note(contracts.Event{T: eventwire.EventStatus, Text: "lecture"})
	if got, busy := turns.lastActivity(); !busy || got != "lecture" {
		t.Fatalf("activity = %q (%v), want the one of the open turn", got, busy)
	}
}

func TestOpeningATurnClearsThePreviousActivity(t *testing.T) {
	turns := newSlot()
	turns.open(time.Now())
	turns.note(contracts.Event{T: eventwire.EventThinking, Text: "premier tour"})
	turns.open(time.Now())
	if got, busy := turns.lastActivity(); busy {
		t.Fatalf("activity = %q at the opening of a turn, want none", got)
	}
}
