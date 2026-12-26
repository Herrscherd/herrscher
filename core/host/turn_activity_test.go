package host

import (
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/timeline"
)

func TestTheActivityLineKeepsTheLastThinkingOrStatusFrameOfTheTurn(t *testing.T) {
	var line activityLine
	line.note(contracts.Event{T: eventwire.EventThinking, Text: "je lis le dépôt"})
	line.note(contracts.Event{T: eventwire.EventChunk, Text: "texte de la réponse"})
	if got := line.current(); got != "je lis le dépôt" {
		t.Fatalf("activity = %q, want the last thinking frame, text chunks ignored", got)
	}
	line.note(contracts.Event{T: eventwire.EventStatus, Text: "Bash go test"})
	if got := line.current(); got != "Bash go test" {
		t.Fatalf("activity = %q, want the last status frame", got)
	}
	line.reset()
	if got := line.current(); got != "" {
		t.Fatalf("activity = %q after the turn reset, want nothing", got)
	}
}

func TestTheActivityLineIsBounded(t *testing.T) {
	var line activityLine
	line.note(contracts.Event{T: eventwire.EventThinking, Text: strings.Repeat("a", timeline.MaxFieldBytes*3)})
	if got := line.current(); len(got) > timeline.MaxFieldBytes {
		t.Fatalf("activity holds %d bytes, want at most %d", len(got), timeline.MaxFieldBytes)
	}
}

func TestOpeningATurnClearsThePreviousActivity(t *testing.T) {
	d, _, _ := newParkingDriver(t, &switchGate{})
	d.activity.note(contracts.Event{T: eventwire.EventThinking, Text: "lecture du tour précédent"})
	d.openTurn(time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC))
	if got := d.activity.current(); got != "" {
		t.Fatalf("activity = %q before any frame of the new turn, want nothing", got)
	}
}
