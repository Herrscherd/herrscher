package bridge

import (
	"context"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
)

type noticeBackend struct{}

func (noticeBackend) Respond(_ context.Context, _ contracts.Prompt, onEvent func(backend.Event)) (string, error) {
	onEvent(backend.Event{Kind: backend.KindNotice, Notice: &contracts.Notice{Code: contracts.CodeResumeLost}})
	return "done", nil
}
func (noticeBackend) Close() error { return nil }

func TestABackendNoticeReachesTheSinkAsItsCode(t *testing.T) {
	sink := &recordSink{}
	if err := runOneTurn(context.Background(), sink, noticeBackend{}, nil, contracts.Event{Body: contracts.InputEvent{Text: "go"}}, contracts.InputEvent{Text: "go"}, &turnController{}, nil, affordances{log: testLogger(), messages: testMessages()}, nil, 0); err != nil {
		t.Fatalf("runOneTurn: %v", err)
	}
	for _, event := range sink.events {
		if event.Body.Type() == contracts.EventBackendNotice && bodyAs[contracts.BackendNoticeEvent](event).Code == int(contracts.CodeResumeLost) {
			return
		}
	}
	t.Fatalf("events = %+v, want a backend notice with code %d", sink.events, contracts.CodeResumeLost)
}
