package bridge

import (
	"errors"
	"log/slog"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/internal/turnsummary"
	"github.com/Herrscherd/herrscher/core/timeline"
)

const (
	backendKindText     = "text"
	backendKindThinking = "thinking"
	backendKindTool     = "tool"
	backendKindToolDone = backend.KindToolDone
	backendKindTodos    = "todos"
	backendKindSubagent = "subagent"
	backendKindReset    = "reset"
	backendKindUsage    = timeline.BackendKindUsage
	backendKindResult   = timeline.BackendKindResult
	backendKindNotice   = backend.KindNotice
)

func inputSize(event backend.Event) int {
	return event.InTokens + event.CacheRead + event.CacheCreate
}

const maxToolCallNameBytes = 256

var errToolCallNameTooLong = errors.New("bridge: a tool call's id or tool is longer than the limit")

type toolCallGuard struct {
	refused    int
	firstError error
	log        *slog.Logger
	tests      turnsummary.TestRuns
}

func validateToolCall(event backend.Event) error {
	if err := event.ValidateToolCall(); err != nil {
		return err
	}
	if event.ToolCall != nil && (len(event.ToolCall.ID) > maxToolCallNameBytes || len(event.ToolCall.Tool) > maxToolCallNameBytes) {
		return errToolCallNameTooLong
	}
	return nil
}

func (g *toolCallGuard) receive(event backend.Event) backend.Event {
	if err := validateToolCall(event); err != nil {
		if g.refused == 0 {
			g.firstError = err
		}
		g.refused++
		event.ToolCall = nil
		return event
	}
	if event.ToolCall == nil {
		return event
	}
	call := *event.ToolCall
	call.At = time.Now().UTC()
	if call.Command != "" {
		masked := cli.RedactCommand(call.Command)
		g.tests.Observe(contracts.ToolCall{ID: call.ID, Tool: call.Tool, State: call.State, Command: masked})
		event.Detail = cli.RedactCommand(event.Detail)
		call.Detail = cli.RedactCommand(call.Detail)
		call.Command = timeline.BoundCommand(masked)
	} else {
		g.tests.Observe(call)
	}
	event.ToolCall = &call
	return event
}

func (g *toolCallGuard) report() {
	if g.refused == 0 {
		return
	}
	g.log.Warn("backend tool calls refused in this turn, their events keep their text and tokens", "count", g.refused, "err", g.firstError)
}

func relayBackendEvent(sink gateway.EventSink, usage *contracts.Spend, event backend.Event) {
	timeline.Absorb(usage, event)
	emitBackendEvent(sink, event, usage.Tokens, usage.TokensIn, usage.CacheRead, usage.CacheCreate)
}

func emitBackendEvent(sink gateway.EventSink, event backend.Event, tokens, tokensIn, cacheRead, cacheCreate int) {
	switch event.Kind {
	case backendKindThinking:
		sink.Emit(contracts.Event{Body: contracts.ThinkingEvent{Text: event.Detail, Spend: contracts.Spend{Tokens: tokens, TokensIn: tokensIn, CacheRead: cacheRead, CacheCreate: cacheCreate}}})
	case backendKindText:
		sink.Emit(contracts.Event{Body: contracts.ChunkEvent{Text: event.Detail, Spend: contracts.Spend{Tokens: tokens, TokensIn: tokensIn, CacheRead: cacheRead, CacheCreate: cacheCreate}}})
	case backendKindTool:
		if text := timeline.BoundField(strings.TrimSpace(event.Tool + " " + event.Detail)); text != "" {
			spend := contracts.Spend{Tokens: tokens, TokensIn: tokensIn, CacheRead: cacheRead, CacheCreate: cacheCreate}
			if event.ToolCall == nil {
				sink.Emit(contracts.Event{Body: contracts.StatusTextEvent{Text: text, Spend: spend}})
			} else {
				sink.Emit(contracts.Event{Body: contracts.StatusToolEvent{Text: text, ToolCall: *event.ToolCall, Spend: spend}})
			}
		}
	case backendKindToolDone:
		if event.ToolCall != nil {
			sink.Emit(contracts.Event{Body: contracts.ToolDoneEvent{ToolCall: *event.ToolCall, Spend: contracts.Spend{Tokens: tokens, TokensIn: tokensIn, CacheRead: cacheRead, CacheCreate: cacheCreate}}})
		}
	case backendKindTodos:
		sink.Emit(contracts.Event{Body: contracts.TodosEvent{Todos: event.Todos}})
	case backendKindSubagent:
		if event.Subagent != nil {
			sink.Emit(contracts.Event{Body: contracts.SubagentEvent{Subagent: *event.Subagent}})
		}
	case backendKindReset:
		sink.Emit(contracts.Event{Body: contracts.ResetEvent{}})
	case backendKindNotice:
		if event.Notice != nil {
			sink.Emit(contracts.Event{Body: contracts.BackendNoticeEvent{Code: int(event.Notice.Code)}})
		}
	}
}
