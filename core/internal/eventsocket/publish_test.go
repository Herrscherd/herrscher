package eventsocket

import (
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/protocol"
	"github.com/Herrscherd/herrscher/core/eventwire"
)

func TestPublishStampsTheInstantOfPublication(t *testing.T) {
	published := time.Date(2026, time.December, 16, 14, 2, 0, 250_000_000, time.UTC)
	es := socketFrom(journalBase)
	defer es.Close()
	es.now = func() time.Time { return published }
	es.Publish("a", contracts.Event{T: eventwire.EventHuman, Text: "q"})
	got := es.journal.CatchUp(protocol.EventCursor{Session: "a", Since: new(uint64(journalBase))}, es.journal.Current())
	if len(got) == 0 || got[0].T != eventwire.EventHuman || got[0].AtMillis != published.UnixMilli() {
		t.Fatalf("journaled event = %+v, want At %d", got, published.UnixMilli())
	}
}

func TestReplayKeepsTheInstantOfPublication(t *testing.T) {
	published := time.Date(2026, time.December, 16, 14, 2, 0, 0, time.UTC)
	es := socketFrom(journalBase)
	defer es.Close()
	es.now = func() time.Time { return published }
	es.Publish("a", contracts.Event{T: eventwire.EventHuman, Text: "q"})
	es.now = func() time.Time { return published.Add(time.Hour) }
	got := es.journal.CatchUp(protocol.EventCursor{Session: "a", Since: new(uint64(journalBase))}, es.journal.Current())
	if len(got) == 0 || got[0].T != eventwire.EventHuman || got[0].AtMillis != published.UnixMilli() {
		t.Fatalf("replay = %+v, want At %d", got, published.UnixMilli())
	}
}
