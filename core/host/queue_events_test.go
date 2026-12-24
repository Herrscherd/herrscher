package host

import (
	"bufio"
	"encoding/json"
	"io"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/obs"
)

type socketTap struct {
	mu     sync.Mutex
	events []contracts.Event
}

func (t *socketTap) record(event contracts.Event) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.events = append(t.events, event)
}

func (t *socketTap) snapshot() []contracts.Event {
	t.mu.Lock()
	defer t.mu.Unlock()
	return append([]contracts.Event(nil), t.events...)
}

func TestQueueChangesReachTheEventsSocketForEachOperation(t *testing.T) {
	es := newEventSocket()
	defer es.closeAll()
	server, client := net.Pipe()
	defer obs.CloseRead(client)
	es.add(server)
	lines := readSocketLines(client, 5)

	driver := newSessionDriver(clitext.NewMessages(), clitext.NewMessages(), "api", nil, make(chan contracts.Event, 1), make(chan contracts.Event, 1), io.Discard)
	driver.emitTap = func(event contracts.Event) { es.Publish("api", event) }
	fx := newQueueFixtureFor(t, driver)

	mustPush(t, driver.queue, inputFrame("à éditer"))
	mustPush(t, driver.queue, inputFrame("à retirer"))
	waiting := driver.queue.snapshot()
	editID, dropID := waiting[0].id, waiting[1].id

	if out, err := fx.run("queue", "edit", "--name", "api", "--id", editID, "--text", "édité"); err != nil || out == "" {
		t.Fatalf("queue edit: %v", err)
	}
	if out, err := fx.run("queue", "drop", "--name", "api", "--id", dropID); err != nil || out == "" {
		t.Fatalf("queue drop: %v", err)
	}
	if got, ok := driver.queue.take(); !ok || got.ev.Text != "édité" {
		t.Fatalf("the turn takes %q ok=%t, want the edited message", got.ev.Text, ok)
	}

	want := []struct {
		op string
		id string
	}{
		{"added", editID},
		{"added", dropID},
		{"edited", editID},
		{"dropped", dropID},
		{"taken", editID},
	}
	var frames socketLines
	select {
	case frames = <-lines:
	case <-time.After(10 * time.Second):
		t.Fatal("the events socket sent fewer than the five queue frames in ten seconds")
	}
	if frames.err != nil {
		t.Fatalf("read the events socket: %v", frames.err)
	}
	if len(frames.lines) != len(want) {
		t.Fatalf("socket sent %d frames, want %d", len(frames.lines), len(want))
	}
	for idx, line := range frames.lines {
		var frame struct {
			Session string `json:"session"`
			T       string `json:"t"`
			Value   string `json:"value"`
			Text    string `json:"text"`
			Queue   struct {
				Op string `json:"op"`
			} `json:"queue"`
		}
		if err := json.Unmarshal([]byte(line), &frame); err != nil {
			t.Fatalf("unmarshal %q: %v", line, err)
		}
		if frame.Session != "api" || frame.T != "queue" || frame.Value != want[idx].id || frame.Queue.Op != want[idx].op || frame.Text != "" {
			t.Fatalf("frame %d = %s, want operation %q on %q for session api with no text", idx, line, want[idx].op, want[idx].id)
		}
	}
}

type socketLines struct {
	lines []string
	err   error
}

func readSocketLines(client net.Conn, count int) <-chan socketLines {
	out := make(chan socketLines, 1)
	go func() {
		reader := bufio.NewReader(client)
		var got socketLines
		for range count {
			line, err := reader.ReadString('\n')
			if err != nil {
				got.err = err
				break
			}
			got.lines = append(got.lines, strings.TrimSpace(line))
		}
		out <- got
	}()
	return out
}

func TestARefusedDropOfAGuaranteedMessageSendsNoQueueEvent(t *testing.T) {
	driver := newSessionDriver(clitext.NewMessages(), clitext.NewMessages(), "api", nil, make(chan contracts.Event, 1), make(chan contracts.Event, 1), io.Discard)
	tap := &socketTap{}
	driver.emitTap = tap.record
	fx := newQueueFixtureFor(t, driver)

	mustPush(t, driver.queue, queued{ev: contracts.Event{T: "input", Who: authorSeed, Text: "tâche"}, guaranteed: true})
	id := driver.queue.snapshot()[0].id
	tap.snapshot()
	if out, err := fx.run("queue", "drop", "--name", "api", "--id", id); err == nil || out != "" {
		t.Fatal("drop of a seed was accepted")
	}
	if n := len(tap.snapshot()); n != 1 {
		t.Fatalf("socket received %d events after a refused drop, want only the add", n)
	}
}
