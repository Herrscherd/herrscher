package host

import (
	"context"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/protocol"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/eventjournal"
	"github.com/Herrscherd/herrscher/core/internal/eventsocket"
	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestPreparedTurnPutsItsOriginOnTheBusAndTheUserEntry(t *testing.T) {
	var entries []state.TranscriptEntry
	journal := eventjournal.New(time.UnixMicro(journalTestBase))
	es := eventsocket.New(journal, time.Now)
	defer es.Close()
	d := testDriver(driverNeeds{
		name:    "s1",
		link:    bridgelink.New(make(chan contracts.Event, 8), make(chan contracts.Event, 8)),
		publish: eventTap(es.Publish, "s1"),
		sink:    sessionSink{Transcript: func(e state.TranscriptEntry) error { entries = append(entries, e); return nil }},
	})

	if _, _, ok := d.prepareTurn(context.Background(), backlog.Item{Event: contracts.Event{T: eventwire.EventInput, Who: "alice", Origin: "passerelle", Text: "bonjour"}}); !ok {
		t.Fatal("prepareTurn refused the turn")
	}

	if len(entries) != 1 || entries[0].Role != "user" || entries[0].Origin != "passerelle" {
		t.Fatalf("user entry = %+v, want role user with origin passerelle", entries)
	}
	var human []protocol.EventFrame
	for _, e := range journal.CatchUp(protocol.EventCursor{Session: "s1", Since: new(uint64(journalTestBase))}, journal.Current()) {
		if e.T == eventwire.EventHuman {
			human = append(human, e)
		}
	}
	if len(human) != 1 || human[0].Origin != "passerelle" || human[0].Text != "bonjour" {
		t.Fatalf("human event on the bus = %+v, want origin passerelle and text bonjour", human)
	}
}

func TestAssistantTraceRecordsNoOrigin(t *testing.T) {
	var entries []state.TranscriptEntry
	d := testDriver(driverNeeds{
		name: "s1",
		link: bridgelink.New(make(chan contracts.Event, 8), make(chan contracts.Event, 8)),
		sink: sessionSink{Transcript: func(e state.TranscriptEntry) error { entries = append(entries, e); return nil }},
	})
	reply := contracts.Event{T: eventwire.EventReply, Text: "salut", Origin: "passerelle", Done: true}

	d.recordTurnTrace(reply, reply, time.Now(), 0)

	if len(entries) != 1 || entries[0].Role != "assistant" {
		t.Fatalf("entries = %+v, want one assistant entry", entries)
	}
	if entries[0].Origin != "" {
		t.Fatalf("assistant entry carries origin %q, want none", entries[0].Origin)
	}
}
