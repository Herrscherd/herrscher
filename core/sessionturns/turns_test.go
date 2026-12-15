package sessionturns

import (
	"errors"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/timeline"
)

func TestGroupMarksOnlyTheTurnsWhoseEndIsInTheTranscript(t *testing.T) {
	turns := Group([]state.TranscriptEntry{
		{Ts: "t1", Role: "user", Text: "first", TurnID: "a"},
		{Ts: "t2", Role: "assistant", Text: "one", TurnID: "a"},
		{Ts: "t3", Role: "user", Text: "second", TurnID: "b"},
	})
	if len(turns) != 2 || !turns[0].Finished || turns[1].Finished {
		t.Fatalf("turns = %+v, want a finished and b running", turns)
	}
	settled := Settled(turns)
	if len(settled) != 1 || settled[0].TurnID != "a" {
		t.Fatalf("settled = %+v, want only a", settled)
	}
}

func TestGroupKeepsAMessageOfTheRunningTurnInThatTurn(t *testing.T) {
	turns := Group([]state.TranscriptEntry{
		{Ts: "t1", Role: "user", Text: "first", TurnID: "a"},
		{Ts: "t2", Role: "user", Text: "more", TurnID: "a"},
		{Ts: "t3", Role: "assistant", Text: "one", TurnID: "a"},
	})
	if len(turns) != 1 || turns[0].Prompt != "first\nmore" || turns[0].Reply != "one" {
		t.Fatalf("turns = %+v, want one turn with both prompts", turns)
	}
}

func TestGroupFinishesAnInterruptedTurn(t *testing.T) {
	turns := Group([]state.TranscriptEntry{
		{Ts: "t1", Role: "user", Text: "first", TurnID: "b"},
		{Ts: "t2", Role: "notice", Kind: state.KindTurnInterrupted, TurnID: "b"},
	})
	if len(turns) != 1 || !turns[0].Interrupted || !turns[0].Finished {
		t.Fatalf("turns = %+v, want an interrupted finished turn", turns)
	}
}

func TestAfterTellsWhetherTheTurnExists(t *testing.T) {
	turns := []Turn{{TurnID: "a"}, {TurnID: "b"}, {TurnID: "c"}}
	after, found := After(turns, "a")
	if !found || len(after) != 2 || after[0].TurnID != "b" {
		t.Fatalf("after a = %+v, found %v", after, found)
	}
	if _, found := After(turns, "zz"); found {
		t.Fatal("an unknown turn must not be found")
	}
}

func TestSettledLeavesOutATurnWithoutAnEndInTheMiddle(t *testing.T) {
	turns := []Turn{{TurnID: "a"}, {TurnID: "b", Finished: true}}
	settled := Settled(turns)
	if len(settled) != 1 || settled[0].TurnID != "b" {
		t.Fatalf("settled = %+v, want only b: a turn with no end must not be replayed as finished", settled)
	}
}

func TestRenderTurnShowsToolLinesAsLiveTurnsDo(t *testing.T) {
	messages := clitext.NewMessages()
	texter := func(key clitext.Key, params clitext.Params) (string, error) {
		return messages.Text(i18n.English, key, params)
	}
	ended := time.Now()
	ok := timeline.Call{ID: "1", Tool: "read", State: contracts.ToolCallSucceeded, EndedAt: &ended, DurationMs: ptr(int64(1500))}
	failed := timeline.Call{ID: "2", Tool: "write", State: contracts.ToolCallFailed, Error: "denied", EndedAt: &ended, DurationMs: ptr(int64(20))}
	rendered, err := RenderTurn(texter, i18n.English, Turn{TurnID: "a", Finished: true, Tools: []timeline.Call{ok, failed}})
	if err != nil {
		t.Fatalf("RenderTurn: %v", err)
	}
	for _, call := range []timeline.Call{ok, failed} {
		want, err := clitext.ToolCallText(func(key clitext.Key, params clitext.Params) (string, error) {
			return messages.Text(i18n.English, key, params)
		}, i18n.English, call)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(rendered, want) {
			t.Fatalf("rendered turn lacks the live tool line %q:\n%s", want, rendered)
		}
	}
}

func TestRenderTurnReportsATextFailure(t *testing.T) {
	failure := errors.New("no catalogue")
	texter := func(clitext.Key, clitext.Params) (string, error) { return "", failure }
	if _, err := RenderTurn(texter, i18n.English, Turn{TurnID: "a"}); !errors.Is(err, failure) {
		t.Fatalf("err = %v, want the texter failure", err)
	}
}

func ptr[T any](value T) *T {
	return &value
}
