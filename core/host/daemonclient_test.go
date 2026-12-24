package host

import (
	"context"
	"io"
	"net"
	"path/filepath"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/obs"
)

func TestSubscribeDaemonEventsStreamsTaggedEvents(t *testing.T) {
	path := testSocketPath(t, "events.sock")
	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer obs.CloseRead(ln)
	go serveDaemonEventLines(ln)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	stream, err := subscribeAt(ctx, clitext.NewMessages(), isolatedRuntimeDir(t), path, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := collectDaemonEvents(ctx, t, stream, 3)
	assertTaggedDaemonEvents(t, got)
}

func serveDaemonEventLines(ln net.Listener) {
	c, acceptErr := ln.Accept()
	if acceptErr != nil {
		return
	}
	defer obs.CloseRead(c)
	events := []DaemonEvent{
		{Session: "alpha", Event: contracts.Event{T: eventwire.EventReply, Text: "hello"}},
		{Session: "beta", Event: contracts.Event{T: eventwire.EventStatus, Text: "working"}},
	}
	for i := range events {
		writeDaemonEventLine(c, events[i])
	}
	obs.LogWriteFailure(c.Write([]byte("{not json\n")))
	writeDaemonEventLine(c, DaemonEvent{Session: "alpha", Event: contracts.Event{T: eventwire.EventReply, Text: "still here", Done: true}})
	_, readErr := io.Copy(io.Discard, c)
	obs.LogCleanup(readErr)
}

func writeDaemonEventLine(w io.Writer, e DaemonEvent) {
	line, marshalErr := marshalWireEvent(wireEvent{Event: e.Event, Session: e.Session, Seq: e.Seq})
	obs.LogCleanup(marshalErr)
	obs.LogWriteFailure(w.Write(line))
}

func collectDaemonEvents(ctx context.Context, t *testing.T, stream <-chan DaemonEvent, n int) []DaemonEvent {
	t.Helper()
	var got []DaemonEvent
	for len(got) < n {
		select {
		case e, ok := <-stream:
			if !ok {
				t.Fatalf("stream closed after %d events", len(got))
			}
			got = append(got, e)
		case <-ctx.Done():
			t.Fatalf("timed out after %d events", len(got))
		}
	}
	return got
}

func assertTaggedDaemonEvents(t *testing.T, got []DaemonEvent) {
	t.Helper()
	if got[0].Session != "alpha" || got[0].Text != "hello" {
		t.Errorf("first event = %+v", got[0])
	}
	if got[1].Session != "beta" {
		t.Errorf("second event = %+v", got[1])
	}
	if got[2].Text != "still here" {
		t.Errorf("stream did not survive an unreadable line: %+v", got[2])
	}
}

func TestSubscribeDaemonEventsClosesWhenTheDaemonGoesAway(t *testing.T) {
	path := testSocketPath(t, "events.sock")
	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "unix", path)
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		c, acceptErr := ln.Accept()
		if acceptErr != nil {
			return
		}
		obs.CloseRead(c)
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	stream, err := subscribeAt(ctx, clitext.NewMessages(), isolatedRuntimeDir(t), path, nil)
	if err != nil {
		t.Fatal(err)
	}
	select {
	case _, ok := <-stream:
		if ok {
			t.Fatal("expected a closed stream, got an event")
		}
	case <-ctx.Done():
		t.Fatal("stream stayed open after the daemon closed the connection")
	}
}

func TestSubscribeDaemonEventsFailsWithoutADaemon(t *testing.T) {
	_, err := subscribeAt(context.Background(), clitext.NewMessages(), isolatedRuntimeDir(t), testSocketPath(t, "absent.sock"), nil)
	if err == nil {
		t.Fatal("expected an error when nothing is listening")
	}
}

func TestServingPIDReportsTheHolderAndNooneElse(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	if pid, ok := ServingPID(statePath); ok {
		t.Fatalf("nobody is serving, got pid %d", pid)
	}
	unlock, err := LockState(clitext.NewMessages(), statePath)
	if err != nil {
		t.Fatal(err)
	}
	pid, ok := ServingPID(statePath)
	if !ok {
		t.Fatal("a daemon holds the lock but ServingPID says nobody does")
	}
	if pid <= 0 {
		t.Fatalf("ServingPID = %d, want the holder's pid", pid)
	}
	unlock()
	if _, ok := ServingPID(statePath); ok {
		t.Fatal("the lock was released but ServingPID still reports a holder")
	}
}

func TestParseAttachmentPathsEncodesAwkwardNames(t *testing.T) {
	atts, err := parseAttachmentPaths(clitext.NewMessages(), `["/tmp/a b#c?.png","/tmp/plain.pdf"]`)
	if err != nil {
		t.Fatal(err)
	}
	if len(atts) != 2 {
		t.Fatalf("got %d attachments, want 2", len(atts))
	}
	if atts[0].URL != "file:///tmp/a%20b%23c%3F.png" {
		t.Errorf("url = %q", atts[0].URL)
	}
	if atts[0].Filename != "a b#c?.png" {
		t.Errorf("filename = %q", atts[0].Filename)
	}
}

func TestParseAttachmentPathsRejectsNonJSON(t *testing.T) {
	if _, err := parseAttachmentPaths(clitext.NewMessages(), "/tmp/a.png,/tmp/b.png"); err == nil {
		t.Fatal("a bare comma list must be refused, not silently read as one path")
	}
	if atts, err := parseAttachmentPaths(clitext.NewMessages(), ""); err != nil || atts != nil {
		t.Fatalf("empty = %v, %v; want no attachments and no error", atts, err)
	}
}
