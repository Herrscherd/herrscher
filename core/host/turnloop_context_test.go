package host

import (
	"context"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
	"github.com/Herrscherd/herrscher/core/internal/session/live"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

func recordedTurn(t *testing.T, events ...contracts.Event) transcripts.Entry {
	t.Helper()
	a := &fanRecorder{}
	a.feed("vas-y")
	toBridge := make(chan contracts.Event, 8)
	fromBridge := make(chan contracts.Event, 8)
	entries := make(chan transcripts.Entry, 8)
	d := testDriver(driverNeeds{
		name:      "s1",
		following: followedBy(plugin.GatewaySet{Gateway: a, Reader: a}),
		link:      bridgelink.New(toBridge, fromBridge),
		sink:      sessionSink{Transcript: func(e transcripts.Entry) error { entries <- e; return nil }},
	})
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	startDriver(ctx, t, d)

	select {
	case in := <-toBridge:
		if in.Body.Type() != contracts.EventInput {
			t.Fatalf("first frame to the bridge = %+v, want input", in)
		}
	case <-time.After(time.Second):
		t.Fatal("driver never opened a turn")
	}
	for idx := range events {
		e := events[idx]
		fromBridge <- e
	}
	deadline := time.After(2 * time.Second)
	for {
		select {
		case e := <-entries:
			if e.Role == "assistant" {
				return e
			}
		case <-deadline:
			t.Fatal("the turn was never recorded")
		}
	}
}

func TestTurnRecordsTheLiveContextNotTheBillingTotals(t *testing.T) {
	got := recordedTurn(
		t,
		contracts.Event{Body: contracts.ChunkEvent{Text: "un", Spend: contracts.Spend{TokensIn: 5, CacheRead: 40_000}}},
		contracts.Event{Body: contracts.ChunkEvent{Text: "deux", Spend: contracts.Spend{TokensIn: 5, CacheRead: 60_000}}},
		contracts.Event{Body: contracts.ReplyEvent{Text: "fini", Spend: contracts.Spend{TokensIn: 11, CacheRead: 334_662, CacheCreate: 5_831}}},
	)
	if got.CtxTokens != 60_005 {
		t.Fatalf("ctx_tokens = %d, want the last mid-turn prompt (60005)", got.CtxTokens)
	}
	if got.CacheRead != 334_662 {
		t.Fatalf("cache_read = %d, want the turn's billing total kept intact", got.CacheRead)
	}
}

func TestASingleMessageTurnRecordsItsOwnPrompt(t *testing.T) {
	got := recordedTurn(
		t,
		contracts.Event{Body: contracts.ReplyEvent{Text: "fini", Spend: contracts.Spend{TokensIn: 11, CacheRead: 40_000, CacheCreate: 500}}},
	)
	if got.CtxTokens != 40_511 {
		t.Fatalf("ctx_tokens = %d, want the turn's only prompt (40511)", got.CtxTokens)
	}
}

func startDriver(parent context.Context, t *testing.T, d *live.Session) func() {
	t.Helper()
	ctx, cancel := context.WithCancel(parent)
	stopped := make(chan struct{})
	stop := func() {
		cancel()
		<-stopped
	}
	t.Cleanup(stop)
	go func() {
		defer close(stopped)
		d.Run(ctx)
	}()
	return stop
}
