package host

import (
	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"
	"bufio"
	"encoding/json"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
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
	es := testEventSocket()
	defer es.Close()
	server, client := net.Pipe()
	defer obs.CloseRead(client)
	es.Attach(server, func() {})
	lines := readSocketLines(client, 5)

	driver := testDriver(driverNeeds{
		name:    "api",
		link:    bridgelink.New(make(chan contracts.Event, 1), make(chan contracts.Event, 1)),
		publish: func(event contracts.Event) { es.Publish("api", event) },
	})
	sessions := tableOf(driver)

	mustPush(t, driver.Backlog, inputFrame("à éditer"))
	mustPush(t, driver.Backlog, inputFrame("à retirer"))
	waiting := driver.Backlog.Waiting()
	editID, dropID := waiting[0].ID, waiting[1].ID

	if out, err := runQueue(WithLocalOperator(t.Context()), t, sessions, "edit", "--name", "api", "--id", editID, "--text", "édité"); err != nil || out == "" {
		t.Fatalf("queue edit: %v", err)
	}
	if out, err := runQueue(WithLocalOperator(t.Context()), t, sessions, "drop", "--name", "api", "--id", dropID); err != nil || out == "" {
		t.Fatalf("queue drop: %v", err)
	}
	if got, ok := driver.Backlog.Next(); !ok || eventview.Of(got.Event).Text != "édité" {
		t.Fatalf("the turn takes %q ok=%t, want the edited message", eventview.Of(got.Event).Text, ok)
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
		if frame.Session != "api" || eventview.Of(frame).Type != "queue" || frame.Value != want[idx].id || frame.Queue.Op != want[idx].op || frame.Text != "" {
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
	tap := &socketTap{}
	driver := testDriver(driverNeeds{name: "api", link: bridgelink.New(make(chan contracts.Event, 1), make(chan contracts.Event, 1)), publish: tap.record})
	sessions := tableOf(driver)

	mustPush(t, driver.Backlog, backlog.Item{Event: contracts.Event{T: "input", Who: "seed", Text: "tâche"}, MustRun: true})
	id := driver.Backlog.Waiting()[0].ID
	tap.snapshot()
	if out, err := runQueue(WithLocalOperator(t.Context()), t, sessions, "drop", "--name", "api", "--id", id); err == nil || out != "" {
		t.Fatal("drop of a seed was accepted")
	}
	if n := len(tap.snapshot()); n != 1 {
		t.Fatalf("socket received %d events after a refused drop, want only the add", n)
	}
}
