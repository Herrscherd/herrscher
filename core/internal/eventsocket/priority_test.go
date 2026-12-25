package eventsocket

import (
	"bufio"
	"encoding/json"
	"net"
	"strconv"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/protocol"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/obs"
)

func TestMarshalSessionEventPreservesCompleteEventIdentity(t *testing.T) {
	want := contracts.Event{
		T: eventwire.EventStatus, Text: "working", Resume: "resume-token",
		Attachments:        []string{"image.png"},
		SessionIncarnation: "incarnation-a",
		TurnID:             "turn-a",
		Agent:              "reviewer",
	}
	line, err := frameLine(protocol.EventFrame{Session: "solo", Event: want})
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		contracts.Event

		Session string `json:"session"`
	}
	if err := json.Unmarshal(line, &got); err != nil {
		t.Fatal(err)
	}
	if got.Session != "solo" ||
		got.T != want.T ||
		got.Text != want.Text ||
		got.Resume != want.Resume ||
		len(got.Attachments) != 1 || got.Attachments[0] != "image.png" ||
		got.SessionIncarnation != want.SessionIncarnation ||
		got.TurnID != want.TurnID ||
		got.Agent != want.Agent {
		t.Fatalf("wire event dropped contract fields: got=%+v want=%+v", got, want)
	}
}

func TestEventSocketMarshalsNestedCoordinationUnchanged(t *testing.T) {
	want := contracts.CoordinationEvent{
		Kind:          "delegated",
		SourceSession: "lead",
		TargetSession: "roblox-scripter-w",
		Agent:         "roblox-scripter",
		Summary:       "modifier les nametags",
	}
	line, err := frameLine(protocol.EventFrame{Session: "lead", Event: contracts.Event{
		T: eventwire.EventReply, Text: "Je délègue.", Done: true, Coordination: &want,
	}})
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Session      string                       `json:"session"`
		Coordination *contracts.CoordinationEvent `json:"coordination"`
	}
	if err := json.Unmarshal(line, &got); err != nil {
		t.Fatal(err)
	}
	if got.Session != "lead" || got.Coordination == nil || *got.Coordination != want {
		t.Fatalf("wire coordination = %+v, want %+v", got.Coordination, want)
	}
}

func TestEventSocketPrioritizesCoordinationWhenTelemetryQueueFull(t *testing.T) {
	server, client := net.Pipe()
	sub := &subscriber{conn: server, ch: make(chan []byte, subscriberBuffer)}
	es := socketFrom(journalBase)
	es.subs[sub] = struct{}{}
	t.Cleanup(func() {
		es.Close()
		obs.LogCleanup(client.Close())
	})

	for range subscriberBuffer {
		es.Publish("lead", contracts.Event{T: eventwire.EventChunk, Text: "backlog"})
	}
	want := contracts.CoordinationEvent{
		Kind:          "delegated",
		SourceSession: "lead",
		TargetSession: "worker",
	}
	es.Publish("lead", contracts.Event{
		T: eventwire.EventReply, Done: true, Coordination: &want,
	})

	go es.serve(sub, es.journal.Current(), func() {})
	obs.LogCleanup(client.SetReadDeadline(time.Now().Add(time.Second)))
	line, err := bufio.NewReader(client).ReadBytes('\n')
	if err != nil {
		t.Fatalf("read prioritized event: %v", err)
	}
	var got struct {
		Coordination *contracts.CoordinationEvent `json:"coordination"`
	}
	if err := json.Unmarshal(line, &got); err != nil {
		t.Fatal(err)
	}
	if got.Coordination == nil || *got.Coordination != want {
		t.Fatalf("first delivered event coordination = %+v, want %+v", got.Coordination, want)
	}
}

func TestEventSocketSendsTheWholeBacklogAfterACoordinationEvent(t *testing.T) {
	server, client := net.Pipe()
	sub := &subscriber{conn: server, ch: make(chan []byte, subscriberBuffer)}
	es := socketFrom(journalBase)
	es.subs[sub] = struct{}{}
	t.Cleanup(func() {
		es.Close()
		obs.LogCleanup(client.Close())
	})
	for idx := range subscriberBuffer {
		es.Publish("lead", contracts.Event{T: eventwire.EventChunk, Text: strconv.Itoa(idx)})
	}
	es.Publish("lead", contracts.Event{T: eventwire.EventReply, Done: true, Coordination: &contracts.CoordinationEvent{Kind: "delegated"}})
	go es.serve(sub, es.journal.Current(), func() {})
	reader := bufio.NewReader(client)
	obs.LogCleanup(client.SetReadDeadline(time.Now().Add(5 * time.Second)))
	for idx := -1; idx < subscriberBuffer; idx++ {
		line, err := reader.ReadBytes('\n')
		if err != nil {
			t.Fatalf("line %d: %v", idx, err)
		}
		var got protocol.EventFrame
		if err := json.Unmarshal(line, &got); err != nil {
			t.Fatal(err)
		}
		if idx < 0 && got.Coordination == nil {
			t.Fatalf("first line = %+v, want the coordination event ahead of the backlog", got.Event)
		}
		if idx >= 0 && (got.T != eventwire.EventChunk || got.Text != strconv.Itoa(idx)) {
			t.Fatalf("backlog line %d = %+v, a coordination event must not push a queued line out", idx, got.Event)
		}
	}
}

func TestEventSocketPreservesFIFOAndTurnIdentity(t *testing.T) {
	server, client := net.Pipe()
	es := socketFrom(journalBase)
	es.Attach(server, func() {})
	t.Cleanup(func() {
		es.Close()
		obs.LogCleanup(client.Close())
	})

	es.Publish("solo", contracts.Event{T: eventwire.EventStatus, Text: "one", TurnID: "turn-1"})
	es.Publish("solo", contracts.Event{T: eventwire.EventReply, Text: "two", Done: true, TurnID: "turn-2"})

	obs.LogCleanup(client.SetReadDeadline(time.Now().Add(time.Second)))
	reader := bufio.NewReader(client)
	var got []struct {
		T      string `json:"t"`
		TurnID string `json:"turn_id"`
	}
	for range 2 {
		line, err := reader.ReadBytes('\n')
		if err != nil {
			t.Fatalf("read event line: %v", err)
		}
		var event struct {
			T      string `json:"t"`
			TurnID string `json:"turn_id"`
		}
		if err := json.Unmarshal(line, &event); err != nil {
			t.Fatal(err)
		}
		got = append(got, event)
	}
	if got[0].T != eventwire.EventStatus || got[0].TurnID != "turn-1" ||
		got[1].T != eventwire.EventReply || got[1].TurnID != "turn-2" {
		t.Fatalf("event socket reordered or dropped identity: %+v", got)
	}
}
