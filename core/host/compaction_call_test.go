package host

import (
	"errors"
	"io"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/compactwire"
)

func TestLateCompactionReplyIsNotTakenByTheNextCompaction(t *testing.T) {
	toBridge := make(chan contracts.Event, 8)
	fromBridge := make(chan contracts.Event, 8)
	d := newSessionDriver(clitext.NewMessages(), clitext.NewMessages(), "s1", nil, toBridge, fromBridge, io.Discard)
	mustStartDemux(t.Context(), t, d)
	request := contracts.CompactRequest{Trigger: contracts.TriggerManual}

	d.compactionWait = 50 * time.Millisecond
	_, err := d.compactThroughBridge(t.Context(), request, func(contracts.BackendEvent) {})
	if !errors.Is(err, errCompactionTimeout) {
		t.Fatalf("first compaction error = %v, want errCompactionTimeout", err)
	}
	first := awaitCompactRequest(t, toBridge)

	d.compactionWait = 5 * time.Second
	seen := make(chan string, 8)
	done := make(chan error, 1)
	go func() {
		_, err := d.compactThroughBridge(t.Context(), request, func(event contracts.BackendEvent) {
			seen <- event.Detail
		})
		done <- err
	}()
	second := awaitCompactRequest(t, toBridge)
	if second.Who == first.Who {
		t.Fatalf("both compactions carry call id %q: a late reply cannot be told apart", first.Who)
	}

	fromBridge <- compactwire.Answer(first, contracts.Event{T: compactwire.EventProgress, Text: "stale"})
	fromBridge <- compactwire.Answer(second, contracts.Event{T: compactwire.EventResult, Text: "ok", Done: true})
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("second compaction error = %v, want its own result", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the second compaction did not return its own result")
	}
	close(seen)
	for detail := range seen {
		if detail == "stale" {
			t.Fatal("the second compaction took the late reply of the first one")
		}
	}
}

func TestProductionCompactionDeadlineIsTenMinutes(t *testing.T) {
	d := newSessionDriver(clitext.NewMessages(), clitext.NewMessages(), "s1", nil, nil, nil, io.Discard)
	if compactionCallTimeout != 10*time.Minute {
		t.Fatalf("compactionCallTimeout = %v, want 10m", compactionCallTimeout)
	}
	if d.compactionWait != compactionCallTimeout {
		t.Fatalf("production compactionWait = %v, want compactionCallTimeout %v", d.compactionWait, compactionCallTimeout)
	}
}

func awaitCompactRequest(t *testing.T, toBridge <-chan contracts.Event) contracts.Event {
	t.Helper()
	deadline := time.After(2 * time.Second)
	for {
		select {
		case event := <-toBridge:
			if event.T == compactwire.EventRequest {
				return event
			}
		case <-deadline:
			t.Fatal("no compaction request reached the bridge")
		}
	}
}
