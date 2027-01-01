package host

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type usageReplyBackend struct{}

func (usageReplyBackend) Respond(_ context.Context, _ contracts.Prompt, onEvent func(backend.Event)) (string, error) {
	onEvent(backend.Event{Kind: "usage", InTokens: 950})
	return "reply", nil
}

func (usageReplyBackend) Close() error { return nil }

const outlivedSeedBudget = 500 * time.Millisecond

type blockingCompactBackend struct{ usageReplyBackend }

func (blockingCompactBackend) Compact(ctx context.Context, _ backend.CompactRequest, _ func(backend.Event)) (backend.CompactResult, error) {
	<-ctx.Done()
	return backend.CompactResult{}, ctx.Err()
}

type countingCompactBackend struct {
	usageReplyBackend

	calls *atomic.Int32
}

func (b countingCompactBackend) Compact(context.Context, backend.CompactRequest, func(backend.Event)) (backend.CompactResult, error) {
	b.calls.Add(1)
	return backend.CompactResult{TokensAfter: 50_000, TokensMeasured: true}, nil
}

func seedWithAutomaticCompactionAndPublish(t *testing.T, engine backend.Backend, timeout time.Duration, publish func(string, contracts.Event)) (string, error) {
	t.Helper()
	settings := compactSettings(50)
	settings.ContextLimits = map[string]int{backendfixture.Kind: 1000}
	table := newSessionTable(tableNeeds{messages: clitext.NewMessages(), compaction: policyOf(t, settings)})
	runtime := oneShotSeedRuntime{
		asked:    stubSeedDesk(t),
		persists: newPersistWrites(),
		messages: clitext.NewMessages(),
		timeout:  timeout,
		sessions: table,
		publish:  publish,
		backend: func(context.Context, state.Session) (backend.Backend, error) {
			return engine, nil
		},
	}
	sess := state.Session{Person: authz.LocalPersonID, Name: "seed-a", Vendor: backendfixture.Kind, ChannelID: "channel"}
	return runOneShotSeedWithIDRuntime(context.Background(), sess, "tâche", "turn-1", nil, runtime)
}

func TestSeedReturnsItsReplyWhenTheAutomaticCompactionOutlivesTheSeed(t *testing.T) {
	for range 5 {
		reply, err := seedWithAutomaticCompactionAndPublish(t, blockingCompactBackend{}, outlivedSeedBudget, nil)
		if err != nil {
			t.Fatalf("seed error = %v, want the reply that the turn already produced", err)
		}
		if reply != "reply" {
			t.Fatalf("reply = %q, want %q", reply, "reply")
		}
	}
}

func TestSeedReleasesTheBridgeOnlyAfterTheAutomaticCompactionIsServed(t *testing.T) {
	for range 200 {
		var calls atomic.Int32
		reply, err := seedWithAutomaticCompactionAndPublish(t, countingCompactBackend{calls: &calls}, time.Minute, nil)
		if err != nil || reply != "reply" {
			t.Fatalf("seed = (%q, %v), want the reply", reply, err)
		}
		if got := calls.Load(); got != 1 {
			t.Fatalf("compaction calls when the seed returned = %d, want 1: the bridge was released before the turn", got)
		}
	}
}

type contextDeafCompactBackend struct {
	usageReplyBackend

	release <-chan struct{}
}

func (b contextDeafCompactBackend) Compact(context.Context, backend.CompactRequest, func(backend.Event)) (backend.CompactResult, error) {
	<-b.release
	return backend.CompactResult{}, context.Canceled
}

func TestSeedReturnsWhenACompactionIgnoresItsContext(t *testing.T) {
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	type seeded struct {
		reply string
		err   error
	}
	returned := make(chan seeded, 1)
	go func() {
		reply, err := seedWithAutomaticCompactionAndPublish(t, contextDeafCompactBackend{release: release}, cutSeedBudget, nil)
		returned <- seeded{reply: reply, err: err}
	}()
	select {
	case got := <-returned:
		if got.err != nil || got.reply != "reply" {
			t.Fatalf("seed = (%q, %v), want the reply the turn produced", got.reply, got.err)
		}
	case <-time.After(seedReturnGuard):
		t.Fatalf("seed did not return within %v while its compaction ignored the context: it waited on the compaction", seedReturnGuard)
	}
}

const seedReturnGuard = 30 * time.Second
