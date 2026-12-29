package eventsocket

import (
	"bufio"
	"bytes"
	"encoding/json"
	"net"
	"strconv"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/framestest"
)

func sameEncoding(t *testing.T, got, want any) bool {
	t.Helper()
	gotJSON, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	wantJSON, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	return bytes.Equal(gotJSON, wantJSON)
}

func TestMarshalSessionEventPreservesCompleteEventIdentity(t *testing.T) {
	want := contracts.Event{
		Body:               contracts.InputEvent{Text: "working", Attachments: []string{"image.png"}},
		SessionIncarnation: "incarnation-a",
		TurnID:             "turn-a",
		Agent:              "reviewer",
	}
	line, err := frameLine(contracts.EventFrame{Session: "solo", Event: want})
	if err != nil {
		t.Fatal(err)
	}
	var got contracts.EventFrame
	if err := json.Unmarshal(line, &got); err != nil {
		t.Fatal(err)
	}
	if got.Session != "solo" || !sameEncoding(t, got.Event, want) {
		t.Fatalf("wire event dropped contract fields: got=%+v want=%+v", got.Event, want)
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
	line, err := frameLine(contracts.EventFrame{Session: "lead", Event: contracts.Event{
		Body: contracts.StatusCoordinationEvent{Coordination: want},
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
	es := socketFromBase()
	es.subs[sub] = struct{}{}
	t.Cleanup(func() {
		es.Close()
		obs.LogCleanup(client.Close())
	})

	for range subscriberBuffer {
		es.Publish("lead", contracts.Event{Body: contracts.ChunkEvent{Text: "backlog"}})
	}
	want := contracts.CoordinationEvent{
		Kind:          "delegated",
		SourceSession: "lead",
		TargetSession: "worker",
	}
	es.Publish("lead", contracts.Event{Body: contracts.StatusCoordinationEvent{Coordination: want}})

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
	es := socketFromBase()
	es.subs[sub] = struct{}{}
	t.Cleanup(func() {
		es.Close()
		obs.LogCleanup(client.Close())
	})
	for idx := range subscriberBuffer {
		es.Publish("lead", contracts.Event{Body: contracts.ChunkEvent{Text: strconv.Itoa(idx)}})
	}
	es.Publish("lead", contracts.Event{Body: contracts.StatusCoordinationEvent{Coordination: contracts.CoordinationEvent{Kind: "delegated"}}})
	go es.serve(sub, es.journal.Current(), func() {})
	reader := bufio.NewReader(client)
	obs.LogCleanup(client.SetReadDeadline(time.Now().Add(5 * time.Second)))
	for idx := -1; idx < subscriberBuffer; idx++ {
		line, err := reader.ReadBytes('\n')
		if err != nil {
			t.Fatalf("line %d: %v", idx, err)
		}
		var got contracts.EventFrame
		if err := json.Unmarshal(line, &got); err != nil {
			t.Fatal(err)
		}
		if _, coordination := got.Body.(contracts.StatusCoordinationEvent); idx < 0 && !coordination {
			t.Fatalf("first line = %+v, want the coordination event ahead of the backlog", got.Event)
		}
		if idx >= 0 && !framestest.Same([]contracts.EventFrame{got}, "chunk:"+strconv.Itoa(idx)) {
			t.Fatalf("backlog line %d = %+v, a coordination event must not push a queued line out", idx, got.Event)
		}
	}
}

func TestEventSocketPreservesFIFOAndTurnIdentity(t *testing.T) {
	server, client := net.Pipe()
	es := socketFromBase()
	es.Attach(server, func() {})
	t.Cleanup(func() {
		es.Close()
		obs.LogCleanup(client.Close())
	})

	es.Publish("solo", contracts.Event{TurnID: "turn-1", Body: contracts.StatusTextEvent{Text: "one"}})
	es.Publish("solo", contracts.Event{TurnID: "turn-2", Body: contracts.ReplyEvent{Text: "two"}})

	obs.LogCleanup(client.SetReadDeadline(time.Now().Add(time.Second)))
	reader := bufio.NewReader(client)
	var got []contracts.EventFrame
	for range 2 {
		line, err := reader.ReadBytes('\n')
		if err != nil {
			t.Fatalf("read event line: %v", err)
		}
		var event contracts.EventFrame
		if err := json.Unmarshal(line, &event); err != nil {
			t.Fatal(err)
		}
		got = append(got, event)
	}
	if got[0].Body.Type() != contracts.EventStatus || got[0].TurnID != "turn-1" ||
		got[1].Body.Type() != contracts.EventReply || got[1].TurnID != "turn-2" {
		t.Fatalf("event socket reordered or dropped identity: %+v", got)
	}
}
