package bridge

import (
	"context"
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher/core/compactwire"
)

type compactingBackend struct {
	fakeBackend
}

func (compactingBackend) Compact(_ context.Context, _ backend.CompactRequest, _ func(backend.Event)) (backend.CompactResult, error) {
	return backend.CompactResult{TokensAfter: 7, TokensMeasured: true, Note: "ok"}, nil
}

type collectSink struct {
	events []contracts.Event
}

func (s *collectSink) Emit(event contracts.Event) {
	s.events = append(s.events, event)
}

func compactFrame() contracts.CompactEvent {
	return compactwire.Request("1", backend.CompactRequest{
		Trigger:       contracts.TriggerManual,
		UsageMeasured: true,
		TokensUsed:    10,
		TokenLimit:    100,
	})
}

func bodyOf[T contracts.EventBody](t *testing.T, event contracts.Event) T {
	t.Helper()
	body, ok := event.Body.(T)
	if !ok {
		t.Fatalf("event body is %T, want %T", event.Body, body)
	}
	return body
}

func TestRunCompactReturnsTheBackendResult(t *testing.T) {
	sink := &collectSink{}
	runCompact(context.Background(), sink, compactingBackend{}, nil, nil, 0, compactFrame())
	if len(sink.events) != 1 {
		t.Fatalf("events = %+v, want one result", sink.events)
	}
	got := compactwire.DecodeResult(bodyOf[contracts.CompactResultEvent](t, sink.events[0]))
	if got.TokensAfter != 7 || !got.TokensMeasured || got.Note != "ok" {
		t.Fatalf("result = %+v, want 7 measured ok", got)
	}
}

type noticingBackend struct {
	fakeBackend
}

func (noticingBackend) Compact(_ context.Context, _ backend.CompactRequest, _ func(backend.Event)) (backend.CompactResult, error) {
	return backend.CompactResult{TokensAfter: 7, TokensMeasured: true, Note: "ok", Notice: contracts.Notice{Code: contracts.CodeCompacted}}, nil
}

func TestRunCompactCarriesTheNoticeToTheHost(t *testing.T) {
	sink := &collectSink{}
	runCompact(context.Background(), sink, noticingBackend{}, nil, nil, 0, compactFrame())
	if len(sink.events) != 1 {
		t.Fatalf("events = %+v, want one result", sink.events)
	}
	got := compactwire.DecodeResult(bodyOf[contracts.CompactResultEvent](t, sink.events[0]))
	if got.Notice.Code != contracts.CodeCompacted || len(got.Notice.Args) != 0 {
		t.Fatalf("notice = %+v, want compaction.done without arguments", got.Notice)
	}
}

func TestRunCompactRefusesABackendWithoutThePort(t *testing.T) {
	sink := &collectSink{}
	runCompact(context.Background(), sink, fakeBackend{}, nil, nil, 0, compactFrame())
	if len(sink.events) != 1 {
		t.Fatalf("events = %+v, want one no-port failure", sink.events)
	}
	if err := compactwire.DecodeFailure(bodyOf[contracts.CompactErrorEvent](t, sink.events[0])); !errors.Is(err, compactwire.ErrNoCompactor) {
		t.Fatalf("failure = %v, want the no-compactor refusal", err)
	}
}
