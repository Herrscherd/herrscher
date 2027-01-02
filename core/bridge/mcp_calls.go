package bridge

import (
	"cmp"
	"context"
	"slices"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/mcpname"
)

// MCPCall is the number of calls of one MCP tool a finished turn started, for the agent that ran them.
type MCPCall struct {
	Time  time.Time
	Tool  string
	Count int
	Agent string
	Turn  string
}

// MCPCallSink takes the MCP calls a finished turn started. The bridge calls it at most once per turn, and a failure never stops the turn.
type MCPCallSink interface {
	Record(ctx context.Context, calls []MCPCall) error
}

func observeMCPCall(started *startedMCPCalls, call *contracts.ToolCall) {
	if call == nil || call.State != contracts.ToolCallStarted || !mcpname.IsTool(call.Tool) {
		return
	}
	started.add(call.ID, call.Tool)
}

func recordMCPCalls(ctx context.Context, aff affordances, event contracts.Event, started *startedMCPCalls) {
	if aff.mcpCalls == nil {
		return
	}
	calls := started.calls(time.Now().UTC(), event.Agent, event.TurnID)
	if len(calls) == 0 {
		return
	}
	recordCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), openingTimeout)
	defer cancel()
	if err := aff.mcpCalls.Record(recordCtx, calls); err != nil {
		aff.log.Warn("recording the MCP calls reported an error; the turn goes on", "err", err)
	}
}

type startedMCPCalls struct {
	seen   map[string]bool
	counts map[string]int
}

func newStartedMCPCalls() *startedMCPCalls {
	return &startedMCPCalls{seen: make(map[string]bool), counts: make(map[string]int)}
}

func (s *startedMCPCalls) add(callID, tool string) {
	if s.seen[callID] {
		return
	}
	s.seen[callID] = true
	s.counts[tool]++
}

func (s *startedMCPCalls) calls(instant time.Time, agent, turn string) []MCPCall {
	out := make([]MCPCall, 0, len(s.counts))
	for tool, count := range s.counts {
		out = append(out, MCPCall{Time: instant, Tool: tool, Count: count, Agent: agent, Turn: turn})
	}
	slices.SortFunc(out, func(first, second MCPCall) int { return cmp.Compare(first.Tool, second.Tool) })
	return out
}
