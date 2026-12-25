package eventsocket

import (
	"bufio"
	"encoding/json"
	"net"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/protocol"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/outbox"
)

func TestMarshalSessionEvent(t *testing.T) {
	line, err := frameLine(protocol.EventFrame{Session: "sess-1", Event: contracts.Event{
		T: eventwire.EventThinking, Who: "seed", Text: "je réfléchis", Value: "", Done: false, Cost: 0,
	}})
	if err != nil {
		t.Fatal(err)
	}
	if n := len(line); n == 0 || line[n-1] != '\n' {
		t.Fatalf("line must be newline-terminated: %q", line)
	}
	var got struct {
		Session string  `json:"session"`
		T       string  `json:"t"`
		Who     string  `json:"who"`
		Text    string  `json:"text"`
		Done    bool    `json:"done"`
		Cost    float64 `json:"cost"`
	}
	if err := json.Unmarshal(line, &got); err != nil {
		t.Fatal(err)
	}
	if got.Session != "sess-1" || got.T != eventwire.EventThinking || got.Who != "seed" || got.Text != "je réfléchis" {
		t.Fatalf("wire event = %+v", got)
	}
}

func TestEventSocketPublishReachesSubscriber(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		es := socketFrom(journalBase)
		defer es.Close()
		server, client := net.Pipe()
		defer obs.CloseRead(client)
		es.Attach(server, func() {})

		es.Publish("sess-1", contracts.Event{T: eventwire.EventChunk, Text: "hello"})

		line, err := bufio.NewReader(client).ReadString('\n')
		if err != nil {
			t.Fatalf("read: %v", err)
		}
		var got struct {
			Session string `json:"session"`
			T       string `json:"t"`
			Text    string `json:"text"`
		}
		if err := json.Unmarshal([]byte(line), &got); err != nil {
			t.Fatalf("unmarshal %q: %v", line, err)
		}
		if got.Session != "sess-1" || got.T != eventwire.EventChunk || got.Text != "hello" {
			t.Fatalf("received %+v", got)
		}
	})
}

func TestPublishNilSocketNoop(_ *testing.T) {
	var es *Socket
	es.Publish("s", contracts.Event{T: eventwire.EventChunk})
}

func TestMarshalWireEventWritesAtMsOnlyWhenStamped(t *testing.T) {
	stamped, err := frameLine(protocol.EventFrame{Session: "s1", Seq: 3, Event: contracts.Event{T: eventwire.EventHuman, Text: "q", AtMillis: 1795000000123}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(stamped), `"at_ms":1795000000123`) {
		t.Fatalf("stamped line = %s, want the at_ms key with the publication instant", stamped)
	}

	unstamped, err := frameLine(protocol.EventFrame{Session: "s1", Seq: 4, Event: contracts.Event{T: eventwire.EventHuman, Text: "q"}})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(unstamped), `"at_ms"`) {
		t.Fatalf("unstamped line = %s, want no at_ms key", unstamped)
	}
}

func TestEveryEventFrameCarriesTheProtocolVersion(t *testing.T) {
	line, err := frameLine(protocol.EventFrame{Session: "s1", Event: contracts.Event{T: eventwire.EventChunk, Text: "hi"}})
	if err != nil {
		t.Fatal(err)
	}
	var frame protocol.EventFrame
	if err := json.Unmarshal(line, &frame); err != nil {
		t.Fatal(err)
	}
	if frame.Protocol != protocol.Version {
		t.Fatalf("frame protocol = %d, want %d", frame.Protocol, protocol.Version)
	}
}

func TestMalformedCursorAnswersWithItsErrorCode(t *testing.T) {
	server, client := net.Pipe()
	t.Cleanup(func() { obs.LogCleanup(client.Close()) })
	socket := socketFrom(journalBase)
	sub := &subscriber{conn: server, ch: make(chan []byte, 1)}
	var outcome cursorOutcome
	var open bool
	done := make(chan struct{})
	go func() {
		defer close(done)
		outcome, open = socket.catchUp(sub, 0)
	}()
	if _, err := client.Write([]byte("{not a cursor\n")); err != nil {
		t.Fatal(err)
	}
	line, err := bufio.NewReader(client).ReadBytes('\n')
	if err != nil {
		t.Fatalf("read the answer: %v", err)
	}
	<-done
	if outcome != cursorUnreadable || open {
		t.Fatalf("catchUp = %v, %v, want an unreadable cursor that ends the subscription", outcome, open)
	}
	var frame protocol.EventFrame
	if err := json.Unmarshal(line, &frame); err != nil {
		t.Fatal(err)
	}
	if frame.T != protocol.EventError || frame.Value != string(protocol.ErrorMalformedCursor) {
		t.Fatalf("answer = %+v, want an error event with malformed_cursor", frame)
	}
}

func TestOutboundFilesLeaveTheSocketWithoutPaths(t *testing.T) {
	value, err := outbox.Encode(outbox.Frame{
		Dir:     "/var/outbox/s1/turn",
		Files:   []contracts.OutboundFile{{Path: "/var/outbox/s1/turn/report.md", Name: "report.md", ContentType: "text/markdown"}},
		Refused: []string{"big.bin"},
	})
	if err != nil {
		t.Fatal(err)
	}
	event, ok := forWire(contracts.Event{T: outbox.EventFiles, Value: value})
	if !ok {
		t.Fatal("a readable outbound frame was dropped")
	}
	if strings.Contains(event.Value, "/var/outbox") || strings.Contains(event.Value, "Path") {
		t.Fatalf("the wire value still holds the daemon's paths: %s", event.Value)
	}
	var frame protocol.OutboundFrame
	if err := json.Unmarshal([]byte(event.Value), &frame); err != nil {
		t.Fatal(err)
	}
	if len(frame.Files) != 1 || frame.Files[0].Name != "report.md" || frame.Files[0].ContentType != "text/markdown" || !slices.Equal(frame.Refused, []string{"big.bin"}) {
		t.Fatalf("wire frame = %+v", frame)
	}
}

func TestUnreadableOutboundFramesAreNotPublished(t *testing.T) {
	if _, ok := forWire(contracts.Event{T: outbox.EventFiles, Value: "{not json"}); ok {
		t.Fatal("an unreadable outbound frame was published")
	}
}

func TestCursorWithSinceAndNoSessionAnswersMalformedCursor(t *testing.T) {
	server, client := net.Pipe()
	t.Cleanup(func() { obs.LogCleanup(client.Close()) })
	deadline := time.Now().Add(5 * time.Second)
	obs.LogCleanup(server.SetDeadline(deadline))
	obs.LogCleanup(client.SetDeadline(deadline))
	socket := socketFrom(journalBase)
	sub := &subscriber{conn: server, ch: make(chan []byte, 1)}
	var outcome cursorOutcome
	var open bool
	done := make(chan struct{})
	go func() {
		defer close(done)
		outcome, open = socket.catchUp(sub, 0)
	}()
	if _, err := client.Write([]byte(`{"since":3}` + "\n")); err != nil {
		t.Fatal(err)
	}
	line, err := bufio.NewReader(client).ReadBytes('\n')
	if err != nil {
		t.Fatalf("read the answer: %v", err)
	}
	<-done
	if outcome != cursorUnreadable || open {
		t.Fatalf("catchUp = %v, %v, want an unreadable cursor that ends the subscription", outcome, open)
	}
	var frame protocol.EventFrame
	if err := json.Unmarshal(line, &frame); err != nil {
		t.Fatal(err)
	}
	if frame.T != protocol.EventError || frame.Value != string(protocol.ErrorMalformedCursor) {
		t.Fatalf("answer = %+v, want an error event with malformed_cursor", frame)
	}
}
