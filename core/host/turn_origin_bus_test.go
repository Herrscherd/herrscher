package host

import (
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/protocol"
	"github.com/Herrscherd/herrscher/core/internal/eventjournal"
	"github.com/Herrscherd/herrscher/core/internal/eventsocket"
	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

func TestPreparedTurnPutsItsOriginOnTheBusAndTheUserEntry(t *testing.T) {
	var entries []transcripts.Entry
	journal := eventjournal.New(time.UnixMicro(journalTestBase))
	es := eventsocket.New(journal, time.Now)
	defer es.Close()
	agent := newStandInAgent()
	d := testDriver(driverNeeds{
		name:    "s1",
		link:    agent.link(),
		publish: eventTap(es.Publish, "s1"),
		sink:    sessionSink{Transcript: func(e transcripts.Entry) error { entries = append(entries, e); return nil }},
	})

	agent.isLeftWithoutAnswer(t, d, backlog.Item{Event: contracts.Event{Body: contracts.InputEvent{Who: "alice", Origin: "passerelle", Text: "bonjour"}}})

	if len(entries) != 1 || entries[0].Role != "user" || entries[0].Origin != "passerelle" {
		t.Fatalf("user entry = %+v, want role user with origin passerelle", entries)
	}
	var human []contracts.EventFrame
	for _, e := range journal.CatchUp(protocol.EventCursor{Session: "s1", Since: new(uint64(journalTestBase))}, journal.Current()) {
		if e.Body.Type() == contracts.EventHuman {
			human = append(human, e)
		}
	}
	if len(human) != 1 || eventview.Of(human[0].Event).Origin != "passerelle" || eventview.Of(human[0].Event).Text != "bonjour" {
		t.Fatalf("human event on the bus = %+v, want origin passerelle and text bonjour", human)
	}
}
