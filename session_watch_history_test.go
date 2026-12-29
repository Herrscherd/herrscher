package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/protocol"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/daemonlink"
	"github.com/Herrscherd/herrscher/core/host"
	"github.com/Herrscherd/herrscher/core/sessionturns"
)

func followWithPlan(t *testing.T, asJSON bool, plan replayPlan, replayErr error, live ...daemonlink.Event) (string, error) {
	t.Helper()
	var out bytes.Buffer
	follow := sessionFollow{view: newWatchView(&out, clitext.NewMessages(), i18n.English, asJSON), cursor: protocol.EventCursor{Session: "a"}}
	follow.history = func() (replayPlan, error) { return plan, replayErr }
	daemon := &scriptedDaemon{streams: [][]daemonlink.Event{live}}
	err := follow.run(context.Background(), daemon.subscribe)
	return out.String(), err
}

func replayedFrom(t *testing.T, asJSON bool, turns []sessionturns.Turn, replayErr error, live ...daemonlink.Event) (string, error) {
	t.Helper()
	return followWithPlan(t, asJSON, planReplay(turns, turns), replayErr, live...)
}

func replayOutput(t *testing.T, asJSON bool, turns []sessionturns.Turn, live ...daemonlink.Event) string {
	t.Helper()
	out, err := replayedFrom(t, asJSON, turns, nil, live...)
	if !errors.Is(err, errWatchDaemonLost) {
		t.Fatalf("err = %v, want the daemon lost error after the stream closed", err)
	}
	return out
}

func planOutput(t *testing.T, plan replayPlan, live ...daemonlink.Event) string {
	t.Helper()
	out, err := followWithPlan(t, false, plan, nil, live...)
	if !errors.Is(err, errWatchDaemonLost) {
		t.Fatalf("err = %v, want the daemon lost error after the stream closed", err)
	}
	return out
}

func turnEvent(seq uint64, turnID string, event contracts.Event) daemonlink.Event {
	event.TurnID = turnID
	return watchEvent(seq, "a", event)
}

func optional(value string) *string {
	return &value
}

func selectFrom(t *testing.T, opts watchOptions, turns []sessionturns.Turn) replayPlan {
	t.Helper()
	selector, err := opts.turnSelector()
	if err != nil {
		t.Fatal(err)
	}
	plan, err := selector(turns)
	if err != nil {
		t.Fatal(err)
	}
	return plan
}

func TestReplayShowsASettledTurnOnceAndDropsItsLiveEvents(t *testing.T) {
	turns := []sessionturns.Turn{{TurnID: "t1", Prompt: "replayed-prompt", Reply: "replayed-reply", Finished: true}}
	out := replayOutput(
		t, false, turns,
		turnEvent(1, "t1", contracts.Event{Body: contracts.HumanEvent{Who: "tester", Text: "replayed-prompt"}}),
		turnEvent(2, "t1", contracts.Event{Body: contracts.ChunkEvent{Text: "live-part"}}),
		turnEvent(3, "t1", contracts.Event{Body: contracts.ReplyEvent{Text: "replayed-reply"}}),
		turnEvent(4, "t2", contracts.Event{Body: contracts.ChunkEvent{Text: "next-turn"}}),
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
	out := replayOutput(
		t, false, turns,
		turnEvent(1, "t2", contracts.Event{Body: contracts.ChunkEvent{Text: "running-live"}}),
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
	out := replayOutput(
		t, false, turns,
		turnEvent(1, "t2", contracts.Event{Body: contracts.HumanEvent{Who: "tester", Text: "question"}}),
		turnEvent(2, "t2", contracts.Event{Body: contracts.ChunkEvent{Text: "part-of-t2"}}),
		turnEvent(3, "t2", contracts.Event{Body: contracts.ReplyEvent{Text: "whole-reply"}}),
		turnEvent(4, "t3", contracts.Event{Body: contracts.ChunkEvent{Text: "after"}}),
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

func TestSinceTurnOnTheLastFinishedTurnShowsNothingOfIt(t *testing.T) {
	turns := []sessionturns.Turn{
		{TurnID: "t1", Prompt: "older", Reply: "older-reply", Finished: true},
		{TurnID: "t2", Prompt: "last-prompt", Reply: "last-reply", Finished: true},
	}
	plan := selectFrom(t, watchOptions{sinceTurn: optional("t2")}, turns)
	out := planOutput(
		t, plan,
		turnEvent(1, "t2", contracts.Event{Body: contracts.HumanEvent{Who: "tester", Text: "last-prompt"}}),
		turnEvent(2, "t2", contracts.Event{Body: contracts.ChunkEvent{Text: "last-live"}}),
		turnEvent(3, "t2", contracts.Event{Body: contracts.ReplyEvent{Text: "last-reply"}}),
		turnEvent(4, "t3", contracts.Event{Body: contracts.ChunkEvent{Text: "after"}}),
	)
	for _, leaked := range []string{"last-prompt", "last-live", "last-reply", "older"} {
		if strings.Contains(out, leaked) {
			t.Fatalf("--since-turn on the last finished turn must show nothing of it, found %q:\n%s", leaked, out)
		}
	}
	if !strings.Contains(out, "after") {
		t.Fatalf("the turn after the cursor must stay live:\n%s", out)
	}
}

func TestSinceTurnHidesTheUntaggedTailOfTheLastFinishedTurn(t *testing.T) {
	turns := []sessionturns.Turn{{TurnID: "t1", Prompt: "last-prompt", Reply: "last-reply", Finished: true}}
	plan := selectFrom(t, watchOptions{sinceTurn: optional("t1")}, turns)
	out := planOutput(
		t, plan,
		turnEvent(1, "t1", contracts.Event{Body: contracts.ReplyEvent{Text: "last-reply"}}),
		watchEvent(2, "a", contracts.Event{Body: contracts.StatusTextEvent{Text: "trailing-untagged-status"}}),
		turnEvent(3, "t2", contracts.Event{Body: contracts.HumanEvent{Who: "tester", Text: "next-prompt"}}),
		watchEvent(4, "a", contracts.Event{Body: contracts.StatusTextEvent{Text: "untagged-after-next"}}),
	)
	if strings.Contains(out, "trailing-untagged-status") {
		t.Fatalf("the untagged tail of the last finished turn must stay hidden:\n%s", out)
	}
	if !strings.Contains(out, "next-prompt") || !strings.Contains(out, "untagged-after-next") {
		t.Fatalf("events after the next prompt must stay live:\n%s", out)
	}
}

func TestHistoryHidesEverySettledTurnItDoesNotReplay(t *testing.T) {
	turns := []sessionturns.Turn{
		{TurnID: "t1", Reply: "old-reply", Finished: true},
		{TurnID: "t2", Reply: "recent-reply", Finished: true},
	}
	plan := selectFrom(t, watchOptions{history: optional("1")}, turns)
	out := planOutput(
		t, plan,
		turnEvent(1, "t1", contracts.Event{Body: contracts.ChunkEvent{Text: "old-live"}}),
		turnEvent(2, "t2", contracts.Event{Body: contracts.ReplyEvent{Text: "recent-reply"}}),
	)
	if strings.Contains(out, "old-live") || strings.Count(out, "recent-reply") != 1 {
		t.Fatalf("settled turns must be replayed once or dropped, never shown live:\n%s", out)
	}
}

func TestReplayInJSONWritesOneHistoryLinePerTurn(t *testing.T) {
	turns := []sessionturns.Turn{{TurnID: "t1", Reply: "old", Finished: true}}
	out := replayOutput(t, true, turns, turnEvent(1, "t2", contracts.Event{Body: contracts.ChunkEvent{Text: "live"}}))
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
	plan := selectFrom(t, watchOptions{history: optional("5")}, turns)
	if len(plan.shown) != 2 || plan.shown[0].TurnID != "t1" || plan.shown[1].TurnID != "t2" {
		t.Fatalf("--history 5 = %+v, want the two settled turns", plan.shown)
	}
	plan = selectFrom(t, watchOptions{history: optional("1")}, turns)
	if len(plan.shown) != 1 || plan.shown[0].TurnID != "t2" {
		t.Fatalf("--history 1 = %+v, want t2", plan.shown)
	}
	plan = selectFrom(t, watchOptions{sinceTurn: optional("t1")}, turns)
	if len(plan.shown) != 1 || plan.shown[0].TurnID != "t2" {
		t.Fatalf("--since-turn t1 = %+v, want t2 only", plan.shown)
	}
	if len(plan.hidden) != 2 {
		t.Fatalf("hidden = %v, want both settled turns of the transcript", plan.hidden)
	}
	selector, err := (&watchOptions{sinceTurn: optional("t3")}).turnSelector()
	if err != nil {
		t.Fatal(err)
	}
	if _, selectErr := selector(turns); !errors.Is(selectErr, errWatchRunningTurn) {
		t.Fatalf("--since-turn of the running turn = %v, want the running turn error", selectErr)
	}
	selector, err = (&watchOptions{sinceTurn: optional("zz")}).turnSelector()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := selector(turns); !errors.Is(err, errWatchUnknownTurn) {
		t.Fatalf("--since-turn zz = %v, want the unknown turn error", err)
	}
}

func TestTurnSelectorRefusesABadHistoryCount(t *testing.T) {
	for _, count := range []string{"0", "-1", "many"} {
		opts := watchOptions{history: optional(count)}
		if _, err := opts.turnSelector(); !errors.Is(err, errWatchBadHistory) {
			t.Fatalf("--history %q = %v, want the bad history error", count, err)
		}
	}
}

func parseWatch(t *testing.T, args ...string) (watchOptions, command.Input) {
	t.Helper()
	input, err := host.ParseSessionFollow(clitext.NewMessages(), args)
	if err != nil {
		t.Fatalf("ParseSessionFollow(%q): %v", args, err)
	}
	return watchOptionsFrom(input), input
}

func TestParseWatchArgsReadsTheHistoryFlags(t *testing.T) {
	opts, input := parseWatch(t, "--name", "a", "--history", "3")
	if len(input.Rest) != 0 || opts.history == nil || *opts.history != "3" || opts.name != "a" {
		t.Fatalf("--history = %+v, rest %q", opts, input.Rest)
	}
	opts, input = parseWatch(t, "a", "--since-turn=t9")
	if len(input.Rest) != 0 || opts.sinceTurn == nil || *opts.sinceTurn != "t9" || opts.name != "a" {
		t.Fatalf("--since-turn = %+v, rest %q", opts, input.Rest)
	}
}

func TestWatchOptionsRefuseCombinedCursors(t *testing.T) {
	for _, opts := range []watchOptions{
		{since: optional("1"), history: optional("2")},
		{history: optional("2"), sinceTurn: optional("t")},
		{since: optional("1"), sinceTurn: optional("t")},
	} {
		if !opts.conflicts() {
			t.Fatalf("%+v must conflict", opts)
		}
	}
	alone := watchOptions{history: optional("2")}
	if alone.conflicts() {
		t.Fatal("one cursor alone must not conflict")
	}
}

func TestEmptyFlagValuesAreNotIgnored(t *testing.T) {
	opts, _ := parseWatch(t, "a", "--history", "", "--since", "3")
	if !opts.conflicts() {
		t.Fatal("--history with an empty value must still count as a cursor")
	}
	for _, args := range [][]string{
		{"a", "--history", ""},
		{"a", "--history="},
		{"a", "--since-turn", ""},
		{"a", "--since", ""},
	} {
		_, input := parseWatch(t, args...)
		if blankWatchFlag(input) == "" {
			t.Fatalf("%q must be refused as an empty value", args)
		}
	}
	_, input := parseWatch(t, "a", "--history", "2")
	if blankWatchFlag(input) != "" {
		t.Fatal("a filled flag must not be refused as empty")
	}
}
