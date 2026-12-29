package host

import (
	"context"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

func timelineToolStart(id, tool, detail string, tokens int) contracts.Event {
	call := contracts.ToolCall{ID: id, Tool: tool, Detail: detail, State: contracts.ToolCallStarted, At: time.Date(2026, 11, 22, 10, 0, 0, 0, time.UTC)}
	return contracts.Event{Body: contracts.StatusToolEvent{Text: tool + " " + detail, ToolCall: call, Spend: contracts.Spend{Tokens: tokens}}}
}

func timelineToolDone(id string, tokens int) contracts.Event {
	call := contracts.ToolCall{ID: id, State: contracts.ToolCallSucceeded, At: time.Date(2026, 11, 22, 10, 0, 1, 0, time.UTC)}
	return contracts.Event{Body: contracts.ToolDoneEvent{ToolCall: call, Spend: contracts.Spend{Tokens: tokens}}}
}

func TestEachTurnStartsItsToolTimelineFresh(t *testing.T) {
	toBridge := make(chan contracts.Event, 4)
	fromBridge := make(chan contracts.Event, 16)
	needs, _ := identifiedNeeds(toBridge, fromBridge)
	var replies []transcripts.Entry
	needs.sink.Transcript = func(entry transcripts.Entry) error {
		if entry.Role == "assistant" {
			replies = append(replies, entry)
		}
		return nil
	}
	d := testDriver(needs)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go d.Engine.Run(ctx)
	go func() {
		<-toBridge
		fromBridge <- timelineToolStart("a", "read", "env.go", 4)
		fromBridge <- timelineToolDone("a", 9)
		fromBridge <- contracts.Event{Body: contracts.ReplyEvent{Text: "first", Spend: contracts.Spend{Tokens: 9}}}
		<-toBridge
		fromBridge <- timelineToolStart("a", "grep", "TODO", 12)
		fromBridge <- timelineToolDone("a", 20)
		fromBridge <- contracts.Event{Body: contracts.ReplyEvent{Text: "second", Spend: contracts.Spend{Tokens: 20}}}
	}()

	if reply, err := d.Backlog.Ask(ctx, backlog.Seed{Task: "first task", TurnID: "turn-1"}); err != nil || reply != "first" {
		t.Fatalf("first turn = %q, %v, want first, nil", reply, err)
	}
	if reply, err := d.Backlog.Ask(ctx, backlog.Seed{Task: "second task", TurnID: "turn-2"}); err != nil || reply != "second" {
		t.Fatalf("second turn = %q, %v, want second, nil", reply, err)
	}
	if len(replies) != 2 {
		t.Fatalf("assistant entries = %d, want 2", len(replies))
	}
	first, second := replies[0].Tools, replies[1].Tools
	if len(first) != 1 || first[0].Tool != "read" || first[0].Detail != "env.go" || first[0].State != contracts.ToolCallSucceeded || first[0].Tokens != 0 {
		t.Fatalf("first turn tools = %+v, want one finished read of env.go with zero tokens", first)
	}
	if len(second) != 1 || second[0].ID != "a" || second[0].Tool != "grep" || second[0].Detail != "TODO" || second[0].State != contracts.ToolCallSucceeded || second[0].Tokens != 0 {
		t.Fatalf("second turn tools = %+v, want one new finished grep of TODO with zero tokens, not the first turn's calls", second)
	}
}
