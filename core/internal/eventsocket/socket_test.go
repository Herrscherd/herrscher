package eventsocket

import (
	"bufio"
	"encoding/json"
	"io"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/protocol"
	"github.com/Herrscherd/herrscher/core/internal/eventjournal"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/framestest"
)

const journalBase = 1000

func socketFromBase() *Socket {
	return New(eventjournal.New(time.UnixMicro(journalBase)), time.Now)
}

func TestPublishStampsTheSeqItJournals(t *testing.T) {
	es := socketFromBase()
	defer es.Close()
	es.Publish("a", contracts.Event{Body: contracts.HumanEvent{Text: "q"}})
	es.Publish("a", contracts.Event{Body: contracts.StatusTextEvent{Text: "x"}})
	got := es.journal.CatchUp(protocol.EventCursor{Session: "a", Since: new(uint64(journalBase))}, es.journal.Current())
	if len(got) != 3 || got[0].Seq != journalBase+1 || got[1].Seq != journalBase+2 {
		t.Fatalf("journal = %+v", got)
	}
}

type socketReader struct {
	t       *testing.T
	conn    net.Conn
	scanner *bufio.Scanner
}

func subscribeToSocket(t *testing.T, es *Socket, cursor *protocol.EventCursor) *socketReader {
	t.Helper()
	server, client := net.Pipe()
	t.Cleanup(func() { obs.LogCleanup(client.Close()) })
	es.Attach(server, func() {})
	if cursor != nil {
		line, err := json.Marshal(cursor)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := client.Write(append(line, '\n')); err != nil {
			t.Fatal(err)
		}
	}
	return &socketReader{t: t, conn: client, scanner: bufio.NewScanner(client)}
}

func (r *socketReader) next() contracts.EventFrame {
	r.t.Helper()
	obs.LogCleanup(r.conn.SetReadDeadline(time.Now().Add(5 * time.Second)))
	if !r.scanner.Scan() {
		r.t.Fatalf("socket closed: %v", r.scanner.Err())
	}
	var event contracts.EventFrame
	if err := json.Unmarshal(r.scanner.Bytes(), &event); err != nil {
		r.t.Fatal(err)
	}
	return event
}

func (r *socketReader) read(count int) []contracts.EventFrame {
	r.t.Helper()
	events := make([]contracts.EventFrame, count)
	for idx := range events {
		events[idx] = r.next()
	}
	return events
}

func TestEventSocketReplaysTheCursorBeforeLiveEvents(t *testing.T) {
	es := socketFromBase()
	defer es.Close()
	seen := es.journal.Record("a", contracts.Event{Body: contracts.HumanEvent{Text: "q"}})
	es.Publish("a", contracts.Event{Body: contracts.StatusTextEvent{Text: "missed"}})
	reader := subscribeToSocket(t, es, &protocol.EventCursor{Session: "a", Since: new(seen.Seq)})
	es.Publish("a", contracts.Event{Body: contracts.StatusTextEvent{Text: "live"}})
	if got := reader.read(3); !framestest.Same(got, "status:missed", "caught_up:running", "status:live") {
		t.Fatalf("socket catch-up = %v", framestest.Texts(got))
	}
}

func TestEventSocketWithoutCursorStreamsLiveOnly(t *testing.T) {
	es := socketFromBase()
	defer es.Close()
	es.Publish("a", contracts.Event{Body: contracts.StatusTextEvent{Text: "before"}})
	reader := subscribeToSocket(t, es, nil)
	es.Publish("a", contracts.Event{Body: contracts.StatusTextEvent{Text: "live"}})
	if got := reader.read(1); !framestest.Same(got, "status:live") {
		t.Fatalf("a subscriber without cursor = %v", framestest.Texts(got))
	}
}

func TestEventSocketMarksDroppedLines(t *testing.T) {
	es := socketFromBase()
	defer es.Close()
	reader := subscribeToSocket(t, es, nil)
	for idx := range subscriberBuffer * 2 {
		es.Publish("a", contracts.Event{Body: contracts.StatusTextEvent{Text: strconv.Itoa(idx)}})
	}
	for range subscriberBuffer * 2 {
		if event := reader.next(); event.Body.Type() == contracts.EventGap {
			if gapReasonOf(event) != contracts.GapDropped {
				t.Fatalf("gap value = %q", gapReasonOf(event))
			}
			return
		}
	}
	t.Fatal("a subscriber that lost lines must be told")
}

func TestEventSocketAnswersACursorItCouldNotReadWithItsErrorCode(t *testing.T) {
	cases := []struct {
		name string
		line string
	}{
		{name: "cut before its line ends", line: `{"session":"a"`},
		{name: "null", line: "null\n"},
		{name: "array", line: "[]\n"},
		{name: "string", line: "\"x\"\n"},
		{name: "number", line: "1\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			es := socketFromBase()
			defer es.Close()
			server, client := net.Pipe()
			t.Cleanup(func() { obs.LogCleanup(client.Close()) })
			es.Attach(server, func() {})
			if _, err := client.Write([]byte(tc.line)); err != nil {
				t.Fatal(err)
			}
			reader := &socketReader{t: t, conn: client, scanner: bufio.NewScanner(client)}
			if event := reader.next(); errorCodeOf(event) != contracts.ErrorMalformedCursor {
				t.Fatalf("a cursor it could not read must be answered by the malformed_cursor error, got %+v", event)
			}
		})
	}
}

type endedConn struct {
	net.Conn

	in io.Reader
}

func (c endedConn) Read(p []byte) (int, error) {
	return c.in.Read(p)
}

func TestEventSocketReplaysACursorEndedByTheEndOfTheStream(t *testing.T) {
	es := socketFromBase()
	defer es.Close()
	seen := es.journal.Record("a", contracts.Event{Body: contracts.HumanEvent{Text: "q"}})
	es.Publish("a", contracts.Event{Body: contracts.StatusTextEvent{Text: "missed"}})
	server, client := net.Pipe()
	t.Cleanup(func() { obs.LogCleanup(client.Close()) })
	es.Attach(endedConn{Conn: server, in: strings.NewReader(strings.TrimSuffix(cursorLine(t, protocol.EventCursor{Session: "a", Since: new(seen.Seq)}), "\n"))}, func() {})
	reader := &socketReader{t: t, conn: client, scanner: bufio.NewScanner(client)}
	if got := reader.read(2); !framestest.Same(got, "status:missed", "caught_up:running") {
		t.Fatalf("a cursor ended by the end of the stream must be replayed, got %v", framestest.Texts(got))
	}
}

func subscribeWithLateCursor(t *testing.T, es *Socket, cursor protocol.EventCursor) *socketReader {
	t.Helper()
	reader := subscribeToSocket(t, es, nil)
	time.Sleep(cursorWait * 2)
	line, err := json.Marshal(cursor)
	if err != nil {
		t.Fatal(err)
	}
	obs.LogCleanup(reader.conn.SetWriteDeadline(time.Now().Add(5 * time.Second)))
	if _, err := reader.conn.Write(append(line, '\n')); err != nil {
		t.Fatal(err)
	}
	return reader
}

func TestEventSocketSendsNoGapToALateCursorThatMissedNothing(t *testing.T) {
	es := socketFromBase()
	defer es.Close()
	es.Publish("a", contracts.Event{Body: contracts.StatusTextEvent{Text: "seen"}})
	reader := subscribeWithLateCursor(t, es, protocol.EventCursor{Session: "a", Since: new(es.journal.Current())})
	es.Publish("a", contracts.Event{Body: contracts.StatusTextEvent{Text: "live"}})
	if event := reader.next(); event.Body.Type() != contracts.EventStatus || textOf(event) != "live" {
		t.Fatalf("a late cursor with nothing to replay must not gap the live stream, got %+v", event)
	}
}

func TestEventSocketSignalsADroppedGapToALateCursorThatMissedEvents(t *testing.T) {
	es := socketFromBase()
	defer es.Close()
	es.Publish("a", contracts.Event{Body: contracts.StatusTextEvent{Text: "missed"}})
	reader := subscribeWithLateCursor(t, es, protocol.EventCursor{Session: "a", Since: new(uint64(journalBase))})
	if event := reader.next(); event.Body.Type() != contracts.EventGap || gapReasonOf(event) != contracts.GapDropped {
		t.Fatalf("a late cursor whose replay held events must be answered by a dropped gap, got %+v", event)
	}
}

func TestEventSocketSendsNoGapToALateCursorThatNamesNoSession(t *testing.T) {
	es := socketFromBase()
	defer es.Close()
	es.Publish("a", contracts.Event{Body: contracts.StatusTextEvent{Text: "seen"}})
	reader := subscribeToSocket(t, es, nil)
	sendLateLine(t, reader, "{}\n")
	es.Publish("a", contracts.Event{Body: contracts.StatusTextEvent{Text: "live"}})
	if event := reader.next(); event.Body.Type() != contracts.EventStatus || textOf(event) != "live" {
		t.Fatalf("a late cursor naming no session asks for nothing and must not gap the live stream, got %+v", event)
	}
}

func TestEventSocketSignalsADroppedGapToALateCursorBetweenTheMarksOfAMergedChunk(t *testing.T) {
	es := socketFromBase()
	defer es.Close()
	hel := es.journal.Record("a", contracts.Event{Body: contracts.ChunkEvent{Text: "hel"}})
	es.journal.Record("a", contracts.Event{Body: contracts.ChunkEvent{Text: "lo "}})
	reader := subscribeToSocket(t, es, nil)
	es.Publish("a", contracts.Event{Body: contracts.ChunkEvent{Text: "world"}})
	sendLateLine(t, reader, cursorLine(t, protocol.EventCursor{Session: "a", Since: new(hel.Seq)}))
	for range 2 {
		if event := reader.next(); event.Body.Type() == contracts.EventGap {
			if gapReasonOf(event) != contracts.GapDropped {
				t.Fatalf("gap value = %q", gapReasonOf(event))
			}
			return
		}
	}
	t.Fatal("a late cursor between the marks of a chunk merged after attach must be answered by a dropped gap")
}

func cursorLine(t *testing.T, cursor protocol.EventCursor) string {
	t.Helper()
	line, err := json.Marshal(cursor)
	if err != nil {
		t.Fatal(err)
	}
	return string(line) + "\n"
}

func sendLateLine(t *testing.T, reader *socketReader, line string) {
	t.Helper()
	time.Sleep(cursorWait * 2)
	obs.LogCleanup(reader.conn.SetWriteDeadline(time.Now().Add(5 * time.Second)))
	if _, err := reader.conn.Write([]byte(line)); err != nil {
		t.Fatal(err)
	}
}

func TestEventSocketSignalsADroppedGapToALateCursorThatIsUnreadable(t *testing.T) {
	cases := []struct {
		name string
		line string
	}{
		{name: "not JSON", line: "not json\n"},
		{name: "null", line: "null\n"},
		{name: "array", line: "[]\n"},
		{name: "string", line: "\"x\"\n"},
		{name: "number", line: "1\n"},
		{name: "cut by the byte bound", line: `{"session":"` + strings.Repeat("a", cursorBytes) + `"}` + "\n"},
		{name: "valid object cut by the byte bound", line: `{"session":"a"}` + strings.Repeat(" ", cursorBytes) + "\n"},
		{name: "since without session", line: `{"since":1}` + "\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			es := socketFromBase()
			defer es.Close()
			reader := subscribeToSocket(t, es, nil)
			sendLateLine(t, reader, tc.line)
			if event := reader.next(); event.Body.Type() != contracts.EventGap || gapReasonOf(event) != contracts.GapDropped {
				t.Fatalf("a late cursor that cannot be read must be answered by a dropped gap, got %+v", event)
			}
		})
	}
}

func TestEventSocketSendsNoGapToALateBlankLine(t *testing.T) {
	cases := []struct {
		name string
		line string
	}{
		{name: "empty line", line: "\n"},
		{name: "blanks only", line: " \t \n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			es := socketFromBase()
			defer es.Close()
			reader := subscribeToSocket(t, es, nil)
			sendLateLine(t, reader, tc.line)
			es.Publish("a", contracts.Event{Body: contracts.StatusTextEvent{Text: "live"}})
			if event := reader.next(); event.Body.Type() != contracts.EventStatus || textOf(event) != "live" {
				t.Fatalf("a late blank line must not gap the live stream, got %+v", event)
			}
		})
	}
}

func TestEventSocketDeliversAnEventPublishedBeforeTheLateCursorExactlyOnce(t *testing.T) {
	es := socketFromBase()
	defer es.Close()
	es.Publish("a", contracts.Event{Body: contracts.StatusTextEvent{Text: "seen"}})
	seen := new(es.journal.Current())
	es.Publish("a", contracts.Event{Body: contracts.StatusTextEvent{Text: "window"}})
	reader := subscribeToSocket(t, es, nil)
	es.Publish("a", contracts.Event{Body: contracts.StatusTextEvent{Text: "live"}})
	sendLateLine(t, reader, cursorLine(t, protocol.EventCursor{Session: "a", Since: seen}))
	if event := reader.next(); event.Body.Type() != contracts.EventStatus || textOf(event) != "live" {
		t.Fatalf("an event published after attach must arrive live first, got %+v", event)
	}
	if event := reader.next(); event.Body.Type() != contracts.EventGap || gapReasonOf(event) != contracts.GapDropped {
		t.Fatalf("a late cursor whose window holds an event from before attach must be answered by a dropped gap, got %+v", event)
	}
	es.Publish("a", contracts.Event{Body: contracts.StatusTextEvent{Text: "after"}})
	if event := reader.next(); event.Body.Type() != contracts.EventStatus || textOf(event) != "after" {
		t.Fatalf("the late cursor must not replay an event already sent live, got %+v", event)
	}
}

const otherSessions = 200

func TestEventSocketSignalsDroppedToALateCursorWhoseSessionWasEvicted(t *testing.T) {
	es := socketFromBase()
	defer es.Close()
	last := es.journal.Record("a", contracts.Event{Body: contracts.StatusTextEvent{Text: "last"}})
	for idx := range otherSessions {
		es.Publish("s"+strconv.Itoa(idx), contracts.Event{Body: contracts.StatusTextEvent{Text: "other"}})
	}
	reader := subscribeToSocket(t, es, nil)
	sendLateLine(t, reader, cursorLine(t, protocol.EventCursor{Session: "a", Since: new(last.Seq)}))
	if event := reader.next(); event.Body.Type() != contracts.EventGap || gapReasonOf(event) != contracts.GapDropped {
		t.Fatalf("a late cursor whose session was evicted is dropped conservatively, got %+v", event)
	}
}

func textOf(frame contracts.EventFrame) string {
	switch body := frame.Body.(type) {
	case contracts.ChunkEvent:
		return body.Text
	case contracts.StatusTextEvent:
		return body.Text
	case contracts.ReplyEvent:
		return body.Text
	}
	return ""
}

func gapReasonOf(frame contracts.EventFrame) contracts.GapReason {
	gap, ok := frame.Body.(contracts.GapEvent)
	if !ok {
		return ""
	}
	return gap.Reason
}

func errorCodeOf(frame contracts.EventFrame) contracts.EventErrorCode {
	failure, ok := frame.Body.(contracts.ErrorEvent)
	if !ok {
		return ""
	}
	return failure.Code
}
