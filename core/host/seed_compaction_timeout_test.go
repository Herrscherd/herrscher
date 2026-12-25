package host

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/contextwindow"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type usageReplyBackend struct{}

func (usageReplyBackend) Respond(_ context.Context, _ contracts.Prompt, onEvent func(contracts.BackendEvent)) (string, error) {
	onEvent(contracts.BackendEvent{Kind: "usage", InTokens: 950})
	return "reply", nil
}

func (usageReplyBackend) Close() error { return nil }

const outlivedSeedBudget = 500 * time.Millisecond

type blockingCompactBackend struct{ usageReplyBackend }

func (blockingCompactBackend) Compact(ctx context.Context, _ contracts.CompactRequest, _ func(contracts.BackendEvent)) (contracts.CompactResult, error) {
	<-ctx.Done()
	return contracts.CompactResult{}, ctx.Err()
}

type countingCompactBackend struct {
	usageReplyBackend

	calls *atomic.Int32
}

func (b countingCompactBackend) Compact(context.Context, contracts.CompactRequest, func(contracts.BackendEvent)) (contracts.CompactResult, error) {
	b.calls.Add(1)
	return contracts.CompactResult{TokensAfter: 50_000, TokensMeasured: true}, nil
}

func seedWithAutomaticCompactionAndPublish(t *testing.T, backend contracts.Backend, timeout time.Duration, publish func(string, contracts.Event)) (string, error) {
	t.Helper()
	table := newSessionTable(clitext.NewMessages(), nil, nil)
	policy := compactPolicy(50, contracts.CompactStageBackend)
	policy.limits = contextwindow.NewLimits("1000", nil)
	table.compaction = policy
	runtime := oneShotSeedRuntime{
		asked:    stubSeedDesk(t),
		persists: newPersistWrites(ignoreOverrun),
		messages: clitext.NewMessages(),
		timeout:  timeout,
		sessions: table,
		publish:  publish,
		backend: func(context.Context, state.Session) (contracts.Backend, error) {
			return backend, nil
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

func (b contextDeafCompactBackend) Compact(context.Context, contracts.CompactRequest, func(contracts.BackendEvent)) (contracts.CompactResult, error) {
	<-b.release
	return contracts.CompactResult{}, context.Canceled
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
