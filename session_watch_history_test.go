package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/host"
	"github.com/Herrscherd/herrscher/core/sessionturns"
)

func replayedFrom(t *testing.T, asJSON bool, turns []sessionturns.Turn, replayErr error, live ...host.DaemonEvent) (string, error) {
	t.Helper()
	var out bytes.Buffer
	follow := sessionFollow{view: newWatchView(&out, clitext.NewMessages(), i18n.English, asJSON), cursor: host.EventCursor{Session: "a"}}
	follow.history = func() ([]sessionturns.Turn, error) { return turns, replayErr }
	daemon := &scriptedDaemon{streams: [][]host.DaemonEvent{live}}
	err := follow.run(context.Background(), daemon.subscribe)
	return out.String(), err
}

func replayOutput(t *testing.T, asJSON bool, turns []sessionturns.Turn, live ...host.DaemonEvent) string {
	t.Helper()
	out, err := replayedFrom(t, asJSON, turns, nil, live...)
	if !errors.Is(err, errWatchDaemonLost) {
		t.Fatalf("err = %v, want the daemon lost error after the stream closed", err)
	}
	return out
}

func turnEvent(seq uint64, turnID string, event contracts.Event) host.DaemonEvent {
	event.TurnID = turnID
	return watchEvent(seq, "a", event)
}

func pick(t *testing.T, opts watchOptions, turns []sessionturns.Turn) []sessionturns.Turn {
	t.Helper()
	selector, err := opts.turnSelector()
	if err != nil {
		t.Fatal(err)
	}
	picked, err := selector(turns)
	if err != nil {
		t.Fatal(err)
	}
	return picked
}

func TestReplayShowsASettledTurnOnceAndDropsItsLiveEvents(t *testing.T) {
	turns := []sessionturns.Turn{{TurnID: "t1", Prompt: "replayed-prompt", Reply: "replayed-reply", Finished: true}}
	out := replayOutput(t, false, turns,
		turnEvent(1, "t1", contracts.Event{T: eventwire.EventHuman, Who: "shan", Text: "replayed-prompt"}),
		turnEvent(2, "t1", contracts.Event{T: eventwire.EventChunk, Text: "live-part"}),
		turnEvent(3, "t1", contracts.Event{T: eventwire.EventReply, Text: "replayed-reply", Done: true}),
		turnEvent(4, "t2", contracts.Event{T: eventwire.EventChunk, Text: "next-turn"}),
	)
	if strings.Count(out, "replayed-reply") != 1 || strings.Count(out, "replayed-prompt") != 1 {
		t.Fatalf("the settled turn must appear once:\n%s", out)
	}
	if strings.Contains(out, "live-part") {
		t.Fatalf("live events of a turn already replayed must be dropped:\n%s", out)
	}
	if !strings.Contains(out, "next-turn") {
		t.Fatalf("the next turn must stay live:\n%s", out)
	}
}

func TestReplayKeepsTheRunningTurnLive(t *testing.T) {
	turns := []sessionturns.Turn{{TurnID: "t1", Reply: "settled", Finished: true}}
	out := replayOutput(t, false, turns,
		turnEvent(1, "t2", contracts.Event{T: eventwire.EventChunk, Text: "running-live"}),
	)
	if !strings.Contains(out, "running-live") {
		t.Fatalf("the turn running at the switch must show its live events:\n%s", out)
	}
}

func TestReplayTurnFinishingDuringTheSwitchAppearsOnce(t *testing.T) {
	turns := []sessionturns.Turn{
		{TurnID: "t1", Reply: "old", Finished: true},
		{TurnID: "t2", Prompt: "question", Reply: "whole-reply", Finished: true},
	}
	out := replayOutput(t, false, turns,
		turnEvent(1, "t2", contracts.Event{T: eventwire.EventHuman, Who: "shan", Text: "question"}),
		turnEvent(2, "t2", contracts.Event{T: eventwire.EventChunk, Text: "part-of-t2"}),
		turnEvent(3, "t2", contracts.Event{T: eventwire.EventReply, Text: "whole-reply", Done: true}),
		turnEvent(4, "t3", contracts.Event{T: eventwire.EventChunk, Text: "after"}),
	)
	if strings.Count(out, "whole-reply") != 1 {
		t.Fatalf("a turn finishing during the switch must appear once:\n%s", out)
	}
	if strings.Contains(out, "part-of-t2") || strings.Count(out, "question") != 1 {
		t.Fatalf("live events of that turn must be dropped, its prompt shown once:\n%s", out)
	}
	if !strings.Contains(out, "after") {
		t.Fatalf("the following turn must stay live:\n%s", out)
	}
}

func TestReplayInJSONWritesOneHistoryLinePerTurn(t *testing.T) {
	turns := []sessionturns.Turn{{TurnID: "t1", Reply: "old", Finished: true}}
	out := replayOutput(t, true, turns, turnEvent(1, "t2", contracts.Event{T: eventwire.EventChunk, Text: "live"}))
	lines := strings.Split(strings.TrimSpace(out), "\n")
	var history historyLine
	if err := json.Unmarshal([]byte(lines[0]), &history); err != nil {
		t.Fatalf("first line %q: %v", lines[0], err)
	}
	if history.Type != watchLineHistory || history.Turn.TurnID != "t1" || !history.Turn.Finished || history.Turn.Reply != "old" {
		t.Fatalf("history line = %+v", history)
	}
	if len(lines) < 2 || !strings.Contains(lines[1], `"seq":1`) {
		t.Fatalf("the live event must follow the history lines:\n%s", out)
	}
}

func TestReplayFailureEndsTheWatch(t *testing.T) {
	failure := errors.New("no transcript")
	if _, err := replayedFrom(t, false, nil, failure); !errors.Is(err, failure) {
		t.Fatalf("err = %v, want the replay failure", err)
	}
}

func TestTurnSelectorPicksSettledTurns(t *testing.T) {
	turns := []sessionturns.Turn{
		{TurnID: "t1", Finished: true},
		{TurnID: "t2", Finished: true},
		{TurnID: "t3"},
	}
	picked := pick(t, watchOptions{history: "5"}, turns)
	if len(picked) != 2 || picked[0].TurnID != "t1" || picked[1].TurnID != "t2" {
		t.Fatalf("--history 5 = %+v, want the two settled turns", picked)
	}
	picked = pick(t, watchOptions{history: "1"}, turns)
	if len(picked) != 1 || picked[0].TurnID != "t2" {
		t.Fatalf("--history 1 = %+v, want t2", picked)
	}
	picked = pick(t, watchOptions{sinceTurn: "t1"}, turns)
	if len(picked) != 1 || picked[0].TurnID != "t2" {
		t.Fatalf("--since-turn t1 = %+v, want t2 only", picked)
	}
	picked = pick(t, watchOptions{sinceTurn: "t3"}, turns)
	if len(picked) != 0 {
		t.Fatalf("--since-turn of the running turn = %+v, want nothing", picked)
	}
	unknown := watchOptions{sinceTurn: "zz"}
	selector, err := unknown.turnSelector()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := selector(turns); !errors.Is(err, errWatchUnknownTurn) {
		t.Fatalf("--since-turn zz = %v, want the unknown turn error", err)
	}
}

func TestTurnSelectorRefusesABadHistoryCount(t *testing.T) {
	for _, count := range []string{"0", "-1", "many"} {
		opts := watchOptions{history: count}
		if _, err := opts.turnSelector(); !errors.Is(err, errWatchBadHistory) {
			t.Fatalf("--history %q = %v, want the bad history error", count, err)
		}
	}
}

func TestParseWatchArgsReadsTheHistoryFlags(t *testing.T) {
	opts, unknown := parseWatchArgs([]string{"--name", "a", "--history", "3"})
	if unknown != "" || opts.history != "3" || opts.name != "a" {
		t.Fatalf("--history = %+v, unknown %q", opts, unknown)
	}
	opts, unknown = parseWatchArgs([]string{"a", "--since-turn=t9"})
	if unknown != "" || opts.sinceTurn != "t9" || opts.name != "a" {
		t.Fatalf("--since-turn = %+v, unknown %q", opts, unknown)
	}
}

func TestWatchOptionsRefuseCombinedCursors(t *testing.T) {
	for _, opts := range []watchOptions{
		{since: "1", history: "2"},
		{history: "2", sinceTurn: "t"},
		{since: "1", sinceTurn: "t"},
	} {
		if !opts.conflicts() {
			t.Fatalf("%+v must conflict", opts)
		}
	}
	alone := watchOptions{history: "2"}
	if alone.conflicts() {
		t.Fatal("one cursor alone must not conflict")
	}
}
