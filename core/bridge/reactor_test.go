package bridge

import (
	"context"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

type reactingOrch struct{ reacted bool }

func (*reactingOrch) Context(context.Context) string { return "" }
func (*reactingOrch) Observe(context.Context, contracts.Prompt, string) error {
	return nil
}
func (*reactingOrch) Consolidate(context.Context) error { return nil }
func (*reactingOrch) Close() error                      { return nil }
func (o *reactingOrch) React(_ context.Context, reply string) string {
	o.reacted = true
	return strings.ReplaceAll(reply, "<mark>", "")
}

func TestHubCallsReactWhenOrchIsReactor(t *testing.T) {
	orch := &reactingOrch{}
	resp := &captureBackend{reply: "hello <mark>world"}
	sink := &recordSink{}
	if err := runOneTurn(context.Background(), sink, resp, orch, contracts.Event{Body: contracts.InputEvent{Text: "hi"}}, contracts.InputEvent{Text: "hi"}, nil, nil, affordances{log: testLogger(), messages: testMessages()}, nil, 0); err != nil {
		t.Fatalf("turn failed: %v", err)
	}
	if !orch.reacted {
		t.Fatalf("React was not invoked")
	}
	last := sink.events[len(sink.events)-1]
	if last.Body.Type() != contracts.EventReply || textOf(last) != "hello world" {
		t.Fatalf("reply not passed through React, got %+v", last)
	}
}

type plainOrch struct{}

func (plainOrch) Context(context.Context) string                          { return "" }
func (plainOrch) Observe(context.Context, contracts.Prompt, string) error { return nil }
func (plainOrch) Consolidate(context.Context) error                       { return nil }
func (plainOrch) Close() error                                            { return nil }

func TestHubUnaffectedByPlainOrchestrator(t *testing.T) {
	resp := &captureBackend{reply: "just text"}
	sink := &recordSink{}
	if err := runOneTurn(context.Background(), sink, resp, plainOrch{}, contracts.Event{Body: contracts.InputEvent{Text: "hi"}}, contracts.InputEvent{Text: "hi"}, nil, nil, affordances{log: testLogger(), messages: testMessages()}, nil, 0); err != nil {
		t.Fatalf("turn failed: %v", err)
	}
	last := sink.events[len(sink.events)-1]
	if textOf(last) != "just text" {
		t.Fatalf("plain orchestrator reply altered: %+v", last)
	}
}
