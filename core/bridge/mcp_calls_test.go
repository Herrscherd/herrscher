package bridge

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

type recordingMCPSink struct {
	calls [][]MCPCall
}

func (r *recordingMCPSink) Record(_ context.Context, calls []MCPCall) error {
	r.calls = append(r.calls, calls)
	return nil
}

type failingMCPSink struct{}

func (failingMCPSink) Record(context.Context, []MCPCall) error {
	return errors.New("disk full")
}

func mcpStarted(id, tool string) *contracts.ToolCall {
	return &contracts.ToolCall{ID: id, Tool: tool, State: contracts.ToolCallStarted}
}

func mcpAffordances(sink MCPCallSink) affordances {
	return affordances{log: slog.New(slog.NewTextHandler(io.Discard, nil)), mcpCalls: sink}
}

func observeAll(started *startedMCPCalls, calls ...*contracts.ToolCall) {
	for _, call := range calls {
		observeMCPCall(started, call)
	}
}

func TestEachStartedCallIsCountedOnce(t *testing.T) {
	started := newStartedMCPCalls()
	observeAll(started, mcpStarted("c1", "mcp__files__read"), mcpStarted("c1", "mcp__files__read"), mcpStarted("c2", "mcp__files__read"))
	calls := started.calls(time.Time{}, "ada", "t1")
	if len(calls) != 1 || calls[0].Count != 2 {
		t.Fatalf("calls = %+v", calls)
	}
}

func TestAFailedCallIsCountedLikeASucceededOne(t *testing.T) {
	started := newStartedMCPCalls()
	observeAll(started, mcpStarted("c1", "mcp__files__read"), &contracts.ToolCall{ID: "c1", Tool: "mcp__files__read", State: contracts.ToolCallFailed})
	calls := started.calls(time.Time{}, "ada", "t1")
	if len(calls) != 1 || calls[0].Count != 1 {
		t.Fatalf("calls = %+v", calls)
	}
}

func TestAnOrdinaryToolIsNotCounted(t *testing.T) {
	started := newStartedMCPCalls()
	observeAll(started, mcpStarted("c1", "Read"), mcpStarted("c2", "mcpToolCall"), nil)
	if calls := started.calls(time.Time{}, "ada", "t1"); len(calls) != 0 {
		t.Fatalf("calls = %+v", calls)
	}
}

func TestNoSinkCallWithoutACall(t *testing.T) {
	sink := &recordingMCPSink{}
	recordMCPCalls(context.Background(), mcpAffordances(sink), contracts.Event{Agent: "ada", TurnID: "t1"}, newStartedMCPCalls())
	if len(sink.calls) != 0 {
		t.Fatalf("sink called %d times without a call", len(sink.calls))
	}
}

func TestOneSinkCallCarriesTheTurnOnce(t *testing.T) {
	sink := &recordingMCPSink{}
	started := newStartedMCPCalls()
	observeAll(started, mcpStarted("c1", "mcp__files__read"), mcpStarted("c2", "mcp__files__write"))
	recordMCPCalls(context.Background(), mcpAffordances(sink), contracts.Event{Agent: "ada", TurnID: "t1"}, started)
	if len(sink.calls) != 1 || len(sink.calls[0]) != 2 {
		t.Fatalf("sink calls = %+v", sink.calls)
	}
	first := sink.calls[0][0]
	if first.Tool != "mcp__files__read" || first.Count != 1 || first.Agent != "ada" || first.Turn != "t1" {
		t.Fatalf("first call = %+v", first)
	}
}

func TestAFailingSinkDoesNotStopTheTurn(t *testing.T) {
	started := newStartedMCPCalls()
	observeAll(started, mcpStarted("c1", "mcp__files__read"))
	recordMCPCalls(context.Background(), mcpAffordances(failingMCPSink{}), contracts.Event{Agent: "ada", TurnID: "t1"}, started)
}

func TestNoSinkIsNoOp(t *testing.T) {
	started := newStartedMCPCalls()
	observeAll(started, mcpStarted("c1", "mcp__files__read"))
	recordMCPCalls(context.Background(), mcpAffordances(nil), contracts.Event{Agent: "ada", TurnID: "t1"}, started)
}
