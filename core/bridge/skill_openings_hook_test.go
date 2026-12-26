package bridge

import (
	"context"
	"errors"
	"log/slog"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/skillopening"
)

type openingSinkSpy struct {
	calls    [][]skillopening.Opening
	failWith error
}

func (s *openingSinkSpy) Record(_ context.Context, openings []skillopening.Opening) error {
	s.calls = append(s.calls, openings)
	return s.failWith
}

func affordancesWithOpeningSink(sink skillopening.Sink) affordances {
	return affordances{
		log:       slog.New(slog.DiscardHandler),
		skillSess: &skillSession{projection: Projection{Openings: sink}},
	}
}

func startedSkillToolCall(id, skill string) *contracts.ToolCall {
	return &contracts.ToolCall{ID: id, Tool: "skill", Skill: skill, State: contracts.ToolCallStarted}
}

func finishedSkillToolCall(id string, state contracts.ToolCallState) *contracts.ToolCall {
	return &contracts.ToolCall{ID: id, Tool: "skill", State: state}
}

func TestNativeSkillCallRecordsItsOpeningOnceItSucceeds(t *testing.T) {
	sink := &openingSinkSpy{}
	aff := affordancesWithOpeningSink(sink)
	opened := skillopening.NewTurn(map[string]int{"deploy": 4})
	observeToolCall(opened, startedSkillToolCall("c1", "deploy"))
	observeToolCall(opened, finishedSkillToolCall("c1", contracts.ToolCallSucceeded))
	recordOpenings(context.Background(), aff, contracts.Event{Agent: "claude", TurnID: "t1"}, opened)
	if len(sink.calls) != 1 || len(sink.calls[0]) != 1 {
		t.Fatalf("sink calls = %v, want one opening", sink.calls)
	}
	got := sink.calls[0][0]
	if got.Skill != "deploy" || got.Version != 4 || got.Agent != "claude" || got.Turn != "t1" {
		t.Fatalf("opening = %+v, want deploy v4 of claude in t1", got)
	}
}

func TestFailedSkillCallRecordsNothing(t *testing.T) {
	sink := &openingSinkSpy{}
	aff := affordancesWithOpeningSink(sink)
	opened := skillopening.NewTurn(map[string]int{"deploy": 4})
	observeToolCall(opened, startedSkillToolCall("c1", "deploy"))
	observeToolCall(opened, finishedSkillToolCall("c1", contracts.ToolCallFailed))
	recordOpenings(context.Background(), aff, contracts.Event{Agent: "claude", TurnID: "t1"}, opened)
	if len(sink.calls) != 0 {
		t.Fatalf("sink calls = %v, want none for a call that failed", sink.calls)
	}
}

func TestSinkFailureDoesNotStopTheTurn(t *testing.T) {
	sink := &openingSinkSpy{failWith: errors.New("disk full")}
	aff := affordancesWithOpeningSink(sink)
	opened := skillopening.NewTurn(map[string]int{"review": 1})
	opened.Marked([]string{"review"})
	recordOpenings(context.Background(), aff, contracts.Event{TurnID: "t2"}, opened)
	if len(sink.calls) != 1 {
		t.Fatalf("sink calls = %d, want the attempt made once", len(sink.calls))
	}
}

func TestNoSinkRecordsNothingAndDoesNotPanic(_ *testing.T) {
	opened := skillopening.NewTurn(map[string]int{"review": 1})
	opened.Marked([]string{"review"})
	recordOpenings(context.Background(), affordances{log: slog.New(slog.DiscardHandler)}, contracts.Event{TurnID: "t3"}, opened)
}
