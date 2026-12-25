package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/protocol"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/daemonlink"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/host"
)

func watchEvent(seq uint64, session string, event contracts.Event) daemonlink.Event {
	return daemonlink.Event{Event: event, Session: session, Seq: seq}
}

type scriptedDaemon struct {
	streams [][]daemonlink.Event
	cursors []protocol.EventCursor
}

func (d *scriptedDaemon) subscribe(_ context.Context, cursor protocol.EventCursor) (<-chan daemonlink.Event, error) {
	d.cursors = append(d.cursors, cursor)
	var events []daemonlink.Event
	if len(d.streams) > 0 {
		events, d.streams = d.streams[0], d.streams[1:]
	}
	stream := make(chan daemonlink.Event, len(events))
	for idx := range events {
		stream <- events[idx]
	}
	close(stream)
	return stream, nil
}

func followedFrom(t *testing.T, asJSON bool, daemon *scriptedDaemon) (string, error) {
	t.Helper()
	var out bytes.Buffer
	follow := sessionFollow{view: newWatchView(&out, clitext.NewMessages(), i18n.English, asJSON), cursor: protocol.EventCursor{Session: "a"}}
	err := follow.run(context.Background(), daemon.subscribe)
	return out.String(), err
}

func followed(t *testing.T, asJSON bool, live ...daemonlink.Event) (string, error) {
	t.Helper()
	return followedFrom(t, asJSON, &scriptedDaemon{streams: [][]daemonlink.Event{live}})
}

func control(session, kind, value string) daemonlink.Event {
	return daemonlink.Event{Event: contracts.Event{T: kind, Value: value}, Session: session}
}

func TestParseWatchArgs(t *testing.T) {
	opts, input := parseWatch(t, "--name", "a", "--since=12", "--json")
	if len(input.Rest) != 0 || opts.name != "a" || opts.since == nil || *opts.since != "12" || !opts.asJSON {
		t.Fatalf("opts = %+v, rest %q", opts, input.Rest)
	}
	if opts, input := parseWatch(t, "a"); len(input.Rest) != 0 || opts.name != "a" {
		t.Fatalf("a bare name = %+v, rest %q", opts, input.Rest)
	}
	for _, args := range [][]string{{"--json", "a"}, {"--history", "3", "a"}, {"--since=12", "a", "--json"}} {
		if opts, input := parseWatch(t, args...); len(input.Rest) != 0 || opts.name != "a" {
			t.Fatalf("%q = %+v, rest %q, want the name a wherever it is written", args, opts, input.Rest)
		}
	}
	for _, args := range [][]string{{"--name"}, {"--deep"}, {"a", "b"}, {"--json", "a", "b"}, {"a", "--since"}} {
		input, err := host.ParseSessionFollow(clitext.NewMessages(), args)
		if err == nil && len(input.Rest) == 0 {
			t.Fatalf("%v must be refused", args)
		}
	}
}

func TestFollowSessionDropsWhatItAlreadyShowed(t *testing.T) {
	out, err := followed(
		t, true,
		watchEvent(1, "a", contracts.Event{T: eventwire.EventHuman, Who: "shan", Text: "q"}),
		watchEvent(3, "a", contracts.Event{T: eventwire.EventChunk, Text: "hel"}),
		control("a", eventwire.EventCaughtUp, eventwire.CaughtUpRunning),
		watchEvent(3, "a", contracts.Event{T: eventwire.EventChunk, Text: "hel"}),
		watchEvent(4, "b", contracts.Event{T: eventwire.EventChunk, Text: "other"}),
		watchEvent(5, "a", contracts.Event{T: eventwire.EventChunk, Text: "lo"}),
	)
	if !errors.Is(err, errWatchDaemonLost) {
		t.Fatalf("a closed stream must end on the daemon lost error, got %v", err)
	}
	var seqs []uint64
	for line := range strings.Lines(out) {
		var event daemonlink.Event
		if err := json.Unmarshal([]byte(line), &event); err != nil {
			t.Fatalf("line %q: %v", line, err)
		}
		seqs = append(seqs, event.Seq)
	}
	if len(seqs) != 4 || seqs[0] != 1 || seqs[1] != 3 || seqs[2] != 0 || seqs[3] != 5 {
		t.Fatalf("seqs = %v, want 1 3 caught_up 5", seqs)
	}
}

func TestFollowSessionTellsTheSeqToResumeFrom(t *testing.T) {
	_, err := followed(t, false, watchEvent(42, "a", contracts.Event{T: eventwire.EventStatus, Text: "x"}))
	if !errors.Is(err, errWatchDaemonLost) || !strings.Contains(err.Error(), "--since 42") {
		t.Fatalf("losing the daemon = %v, want the seq to resume from", err)
	}
}

func TestFollowSessionResumesAfterDroppedLines(t *testing.T) {
	daemon := &scriptedDaemon{streams: [][]daemonlink.Event{
		{watchEvent(7, "a", contracts.Event{T: eventwire.EventHuman, Who: "shan", Text: "q"}), control("", eventwire.EventGap, eventwire.GapDropped)},
		{watchEvent(8, "a", contracts.Event{T: eventwire.EventClosed})},
	}}
	if _, err := followedFrom(t, false, daemon); err != nil {
		t.Fatalf("a resumed watch ends on the close, got %v", err)
	}
	if len(daemon.cursors) != 2 || daemon.cursors[0].Since != nil || daemon.cursors[1].Since == nil || *daemon.cursors[1].Since != 7 {
		t.Fatalf("cursors = %+v, want a resume from seq 7", daemon.cursors)
	}
}

func TestFollowSessionKeepsTheLinesACoordinationEventOvertook(t *testing.T) {
	delegated := contracts.Event{T: eventwire.EventReply, Done: true, Coordination: &contracts.CoordinationEvent{Kind: "delegated"}}
	daemon := &scriptedDaemon{streams: [][]daemonlink.Event{
		{
			watchEvent(9, "a", delegated),
			watchEvent(7, "a", contracts.Event{T: eventwire.EventChunk, Text: "x"}),
			watchEvent(8, "a", contracts.Event{T: eventwire.EventChunk, Text: "y"}),
			control("", eventwire.EventGap, eventwire.GapDropped),
		},
		{watchEvent(9, "a", delegated), watchEvent(10, "a", contracts.Event{T: eventwire.EventClosed})},
	}}
	out, err := followedFrom(t, true, daemon)
	if err != nil {
		t.Fatalf("the watch ends on the close, got %v", err)
	}
	var seqs []uint64
	for line := range strings.Lines(out) {
		var event daemonlink.Event
		if err := json.Unmarshal([]byte(line), &event); err != nil {
			t.Fatalf("line %q: %v", line, err)
		}
		seqs = append(seqs, event.Seq)
	}
	if len(seqs) != 4 || seqs[0] != 9 || seqs[1] != 7 || seqs[2] != 8 || seqs[3] != 10 {
		t.Fatalf("seqs = %v, want 9 7 8 10: the overtaken lines shown, the coordination event once", seqs)
	}
	if since := daemon.cursors[1].Since; since == nil || *since != 8 {
		t.Fatalf("resume cursor = %+v, want since 8, below the coordination event", daemon.cursors[1])
	}
}

func TestFollowSessionBoundsTheCoordinationEventsItRemembers(t *testing.T) {
	follow := sessionFollow{view: newWatchView(io.Discard, clitext.NewMessages(), i18n.English, true), cursor: protocol.EventCursor{Session: "a"}}
	for seq := range uint64(overtakenLimit * 2) {
		event := watchEvent(seq+1, "a", contracts.Event{T: eventwire.EventReply, Coordination: &contracts.CoordinationEvent{Kind: "delegated"}})
		if _, err := follow.take(&event); err != nil {
			t.Fatal(err)
		}
	}
	if len(follow.overtaken) != overtakenLimit || follow.overtaken[1] || !follow.overtaken[overtakenLimit*2] {
		t.Fatalf("remembered %d coordination events, want the latest %d", len(follow.overtaken), overtakenLimit)
	}
}

func TestFollowSessionFollowsARename(t *testing.T) {
	out, err := followed(
		t, false,
		watchEvent(1, "a", contracts.Event{T: eventwire.EventClosed, Value: eventwire.ClosedRenamed, Text: "b"}),
		watchEvent(2, "b", contracts.Event{T: eventwire.EventStatus, Text: "Read x"}),
		watchEvent(3, "b", contracts.Event{T: eventwire.EventClosed}),
	)
	want := "Session a renamed to b, following it.\n  · Read x\nSession b closed.\n"
	if err != nil || out != want {
		t.Fatalf("rename (%v):\n%q\nwant\n%q", err, out, want)
	}
}

func TestFollowSessionLabelsTheCatchUp(t *testing.T) {
	out, err := followed(
		t, false,
		control("a", eventwire.EventGap, eventwire.GapExpired),
		control("a", eventwire.EventCaughtUp, eventwire.CaughtUpIdle),
	)
	if !errors.Is(err, errWatchDaemonLost) {
		t.Fatalf("a closed stream must end on the daemon lost error, got %v", err)
	}
	if !strings.Contains(out, "no longer in the daemon's memory") || !strings.Contains(out, "a is idle") {
		t.Fatalf("catch-up labels missing:\n%s", out)
	}
	out, err = followed(t, false, control("a", eventwire.EventCaughtUp, eventwire.CaughtUpEmpty))
	if !errors.Is(err, errWatchDaemonLost) || !strings.Contains(out, "no event of a") {
		t.Fatalf("an empty catch-up must say so:\n%s", out)
	}
}

func TestWatchOptionsCursor(t *testing.T) {
	opts := watchOptions{name: "My Session", since: optional("12")}
	cursor, err := opts.cursor()
	if err != nil || cursor.Session != "my-session" || cursor.Since == nil || *cursor.Since != 12 {
		t.Fatalf("cursor = %+v, %v", cursor, err)
	}
	opts.since = optional("x")
	if _, err := opts.cursor(); err == nil {
		t.Fatal("a since that is not a number must be refused")
	}
}

func TestFollowSessionRendersATurn(t *testing.T) {
	out, err := followed(
		t, false,
		watchEvent(1, "a", contracts.Event{T: eventwire.EventHuman, Who: "shan", Text: "fix it"}),
		watchEvent(2, "a", contracts.Event{T: eventwire.EventStatus, Text: "Read main.go"}),
		watchEvent(3, "a", contracts.Event{T: eventwire.EventChunk, Text: "Done"}),
		watchEvent(4, "a", contracts.Event{T: eventwire.EventReply, Text: "Done", Done: true, TokensIn: 1200, Tokens: 30, Cost: 0.0123}),
		watchEvent(5, "a", contracts.Event{T: eventwire.EventClosed}),
	)
	if err != nil {
		t.Fatalf("a closed session ends the watch cleanly, got %v", err)
	}
	want := "› shan: fix it\n  · Read main.go\nDone\n  ✓ 1,200 in · 30 out · $0.0123\nSession a closed.\n"
	if out != want {
		t.Fatalf("rendered\n%q\nwant\n%q", out, want)
	}
}

func TestFollowSessionPrintsAReplyThatWasNotStreamed(t *testing.T) {
	out, err := followed(
		t, false,
		watchEvent(1, "a", contracts.Event{T: eventwire.EventHuman, Who: "shan", Text: "q"}),
		watchEvent(2, "a", contracts.Event{T: eventwire.EventReply, Text: "whole reply", Done: true}),
		watchEvent(3, "a", contracts.Event{T: eventwire.EventClosed}),
	)
	if err != nil || !strings.Contains(out, "whole reply\n") {
		t.Fatalf("reply missing (%v):\n%s", err, out)
	}
}

func TestFollowSessionPrintsAProjectChange(t *testing.T) {
	notice := contracts.Notice{Code: contracts.CodeSessionProjectSet, Args: []contracts.Arg{contracts.Text("Name", "a"), contracts.Text("Project", "lib")}}
	out, err := followed(
		t, false,
		watchEvent(1, "a", contracts.Event{T: eventwire.EventProject, Project: "lib", Notice: &notice}),
		watchEvent(2, "a", contracts.Event{T: eventwire.EventClosed}),
	)
	if err != nil || !strings.Contains(out, "session a is now in project lib") {
		t.Fatalf("project change missing (%v):\n%s", err, out)
	}
}

func TestFollowSessionStopsWhenTheDaemonSpeaksAnotherProtocol(t *testing.T) {
	refusal := errors.New("events socket: daemon speaks another protocol version")
	daemon := &scriptedDaemon{streams: [][]daemonlink.Event{{watchEvent(1, "a", contracts.Event{T: eventwire.EventChunk, Text: "hi"}), {Err: refusal}}}}
	_, err := followedFrom(t, false, daemon)
	if !errors.Is(err, refusal) {
		t.Fatalf("follow err = %v, want the protocol refusal", err)
	}
}
