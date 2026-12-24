package host

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"slices"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/protocol"

	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/outbox"
)

func TestEveryEventFrameCarriesTheProtocolVersion(t *testing.T) {
	line, err := marshalSessionEvent("s1", contracts.Event{T: eventwire.EventChunk, Text: "hi"})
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

func TestDaemonEventsDecodeTheVersionTheDaemonWrites(t *testing.T) {
	line, err := marshalSessionEvent("s1", contracts.Event{T: eventwire.EventChunk, Text: "hi"})
	if err != nil {
		t.Fatal(err)
	}
	event, err := decodeDaemonEvent(bytes.TrimSpace(line))
	if err != nil {
		t.Fatalf("decode a frame of this version: %v", err)
	}
	if event.Session != "s1" || event.T != eventwire.EventChunk || event.Text != "hi" {
		t.Fatalf("decoded %+v", event)
	}
}

func TestDaemonEventsRefuseAnotherProtocolVersion(t *testing.T) {
	cases := map[string]string{
		"newer version": fmt.Sprintf(`{"protocol":%d,"session":"s1","t":"chunk"}`, protocol.Version+1),
		"no version":    `{"session":"s1","t":"chunk"}`,
		"version zero":  `{"protocol":0,"session":"s1","t":"chunk"}`,
	}
	for name, line := range cases {
		_, err := decodeDaemonEvent([]byte(line))
		if !errors.Is(err, errEventProtocolMismatch) {
			t.Errorf("%s: err = %v, want errEventProtocolMismatch", name, err)
		}
	}
}

func TestMalformedCursorAnswersWithItsErrorCode(t *testing.T) {
	server, client := net.Pipe()
	t.Cleanup(func() { obs.LogCleanup(client.Close()) })
	socket := newEventSocket()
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
	socket := newEventSocket()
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
