package eventsocket

import (
	"bufio"
	"bytes"
	"encoding/json"
	"log/slog"
	"net"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/protocol"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/framestest"
)

func TestMarshalSessionEvent(t *testing.T) {
	line, err := frameLine(contracts.EventFrame{Session: "sess-1", Event: contracts.Event{
		Body: contracts.ThinkingEvent{Text: "je réfléchis"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if n := len(line); n == 0 || line[n-1] != '\n' {
		t.Fatalf("line must be newline-terminated: %q", line)
	}
	var got struct {
		Session string `json:"session"`
		T       string `json:"t"`
		Text    string `json:"text"`
	}
	if err := json.Unmarshal(line, &got); err != nil {
		t.Fatal(err)
	}
	if got.Session != "sess-1" || got.T != string(contracts.EventThinking) || got.Text != "je réfléchis" {
		t.Fatalf("wire event = %+v", got)
	}
}

func TestEventSocketPublishReachesSubscriber(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		es := socketFromBase()
		defer es.Close()
		server, client := net.Pipe()
		defer obs.CloseRead(client)
		es.Attach(server, func() {})

		es.Publish("sess-1", contracts.Event{Body: contracts.ChunkEvent{Text: "hello"}})

		line, err := bufio.NewReader(client).ReadString('\n')
		if err != nil {
			t.Fatalf("read: %v", err)
		}
		var got contracts.EventFrame
		if err := json.Unmarshal([]byte(line), &got); err != nil {
			t.Fatalf("unmarshal %q: %v", line, err)
		}
		if got.Session != "sess-1" || textOf(got) != "hello" {
			t.Fatalf("received %+v", got)
		}
	})
}

func TestPublishNilSocketNoop(_ *testing.T) {
	var es *Socket
	es.Publish("s", contracts.Event{Body: contracts.ChunkEvent{}})
}

func TestMarshalWireEventWritesAtMsOnlyWhenStamped(t *testing.T) {
	stamped, err := frameLine(contracts.EventFrame{Session: "s1", Seq: 3, Event: contracts.Event{AtMillis: 1795000000123, Body: contracts.HumanEvent{Text: "q"}}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(stamped), `"at_ms":1795000000123`) {
		t.Fatalf("stamped line = %s, want the at_ms key with the publication instant", stamped)
	}

	unstamped, err := frameLine(contracts.EventFrame{Session: "s1", Seq: 4, Event: contracts.Event{Body: contracts.HumanEvent{Text: "q"}}})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(unstamped), `"at_ms"`) {
		t.Fatalf("unstamped line = %s, want no at_ms key", unstamped)
	}
}

func TestEveryEventFrameCarriesTheProtocolVersion(t *testing.T) {
	line, err := frameLine(contracts.EventFrame{Session: "s1", Event: contracts.Event{Body: contracts.ChunkEvent{Text: "hi"}}})
	if err != nil {
		t.Fatal(err)
	}
	var frame contracts.EventFrame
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
	socket := socketFromBase()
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
	var frame contracts.EventFrame
	if err := json.Unmarshal(line, &frame); err != nil {
		t.Fatal(err)
	}
	if errBody, isError := frame.Body.(contracts.ErrorEvent); !isError || errBody.Code != contracts.ErrorMalformedCursor {
		t.Fatalf("answer = %+v, want an error event with malformed_cursor", frame)
	}
}

func TestOutboundFilesLeaveTheSocketWithoutPaths(t *testing.T) {
	turn := contracts.Event{Body: contracts.TurnFilesEvent{
		Dir:     "/var/outbox/s1/turn",
		Files:   []contracts.OutboundFile{{Path: "/var/outbox/s1/turn/report.md", Name: "report.md", ContentType: "text/markdown"}},
		Refused: []string{"big.bin"},
	}}
	line, err := json.Marshal(forWire(turn))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(line), "/var/outbox") {
		t.Fatalf("the wire still holds the daemon's paths: %s", line)
	}
	decoded, err := contracts.DecodeEvent(line)
	if err != nil {
		t.Fatal(err)
	}
	outbound, isOutbound := decoded.Body.(contracts.OutboundFilesEvent)
	if !isOutbound || len(outbound.Files) != 1 || outbound.Files[0].Name != "report.md" || outbound.Files[0].ContentType != "text/markdown" || !slices.Equal(outbound.Refused, []string{"big.bin"}) {
		t.Fatalf("wire event = %+v", decoded.Body)
	}
}

func TestCursorWithSinceAndNoSessionAnswersMalformedCursor(t *testing.T) {
	server, client := net.Pipe()
	t.Cleanup(func() { obs.LogCleanup(client.Close()) })
	deadline := time.Now().Add(5 * time.Second)
	obs.LogCleanup(server.SetDeadline(deadline))
	obs.LogCleanup(client.SetDeadline(deadline))
	socket := socketFromBase()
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
	var frame contracts.EventFrame
	if err := json.Unmarshal(line, &frame); err != nil {
		t.Fatal(err)
	}
	if errBody, isError := frame.Body.(contracts.ErrorEvent); !isError || errBody.Code != contracts.ErrorMalformedCursor {
		t.Fatalf("answer = %+v, want an error event with malformed_cursor", frame)
	}
}

func TestPublishKeepsOutARefusedBodyAndLogsIt(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	es := socketFromBase()
	defer es.Close()
	live := subscribeToSocket(t, es, nil)
	es.Publish("a", contracts.Event{Body: contracts.StatusNoticeEvent{}})
	es.Publish("a", contracts.Event{Body: contracts.StatusTextEvent{Text: "valid"}})

	if got := live.read(1); !framestest.Same(got, "status:valid") {
		t.Fatalf("live subscriber received %v, want only the valid event", framestest.Texts(got))
	}
	replayed := subscribeToSocket(t, es, &protocol.EventCursor{Session: "a", Since: new(uint64(journalBase))})
	if got := replayed.read(2); !framestest.Same(got, "status:valid", "caught_up:running") {
		t.Fatalf("replaying subscriber received %v, want only the valid event", framestest.Texts(got))
	}
	if !strings.Contains(logs.String(), "event not published") || !strings.Contains(logs.String(), "contracts.StatusNoticeEvent") {
		t.Fatalf("refused body not logged: %s", logs.String())
	}
}
