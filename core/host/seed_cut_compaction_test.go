package host

import (
	"context"
	"slices"
	"sync"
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

const (
	cutSeedBudget       = 2 * time.Second
	cutHistoryResult    = "long tool output"
	prunedHistoryResult = "long tool [pruned]"
	pruneKeepChars      = 9
)

type historyEditingBackend struct {
	mu        sync.Mutex
	committed string
	prunes    int
	cutLanded atomic.Bool
}

func newHistoryEditingBackend() *historyEditingBackend {
	return &historyEditingBackend{committed: cutHistoryResult}
}

func (b *historyEditingBackend) Respond(_ context.Context, _ contracts.Prompt, onEvent func(backend.Event)) (string, error) {
	onEvent(backend.Event{Kind: "usage", InTokens: 950})
	return "reply", nil
}

func (b *historyEditingBackend) Close() error { return nil }

func (b *historyEditingBackend) ReadHistory(context.Context) (contracts.History, error) {
	return contracts.History{Messages: []contracts.HistoryMessage{{
		Role:  contracts.RoleAssistant,
		Calls: []contracts.HistoryCall{{ID: "c1", Tool: "Read", Result: b.stored()}},
	}}}, nil
}

func (b *historyEditingBackend) PruneHistory(ctx context.Context, edits []contracts.HistoryEdit) (contracts.PruneOutcome, error) {
	b.mu.Lock()
	b.prunes++
	cut := b.prunes == 1
	staged := pruneText(b.committed, edits)
	b.mu.Unlock()
	if cut {
		b.cutLanded.Store(true)
		<-ctx.Done()
		return contracts.PruneOutcome{}, ctx.Err()
	}
	b.mu.Lock()
	b.committed = staged
	b.mu.Unlock()
	return contracts.PruneOutcome{Edited: len(edits)}, nil
}

func pruneText(text string, edits []contracts.HistoryEdit) string {
	for _, edit := range edits {
		runes := []rune(text)
		if len(runes) > edit.KeepChars {
			text = string(runes[:edit.KeepChars]) + " [pruned]"
		}
	}
	return text
}

func (b *historyEditingBackend) stored() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.committed
}

type historyPruningStage struct{}

func (historyPruningStage) Compact(ctx context.Context, req backend.CompactRequest, _ func(backend.Event)) (backend.CompactResult, error) {
	if _, err := req.History.ReadHistory(ctx); err != nil {
		return backend.CompactResult{}, err
	}
	_, err := req.History.PruneHistory(ctx, []contracts.HistoryEdit{{CallID: "c1", Action: contracts.PruneResult, KeepChars: pruneKeepChars}})
	return backend.CompactResult{}, err
}

type seedEmissions struct {
	mu     sync.Mutex
	events []contracts.Event
}

func (s *seedEmissions) record(_ string, event contracts.Event) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = append(s.events, event)
}

func (s *seedEmissions) kinds() []contracts.EventType {
	s.mu.Lock()
	defer s.mu.Unlock()
	kinds := make([]contracts.EventType, 0, len(s.events))
	for index := range s.events {
		kinds = append(kinds, s.events[index].Body.Type())
	}
	return kinds
}

func seedWithHistoryStage(t *testing.T, engine backend.Backend, budget time.Duration, emissions *seedEmissions) (string, error) {
	t.Helper()
	return seedWithStage(t, historyPruningStage{}, engine, budget, emissions)
}

func seedWithStage(t *testing.T, stage backend.Compactor, engine backend.Backend, budget time.Duration, emissions *seedEmissions) (string, error) {
	t.Helper()
	settings := withStage(compactSettings(50, "oak"), "oak", stage)
	settings.ContextLimits = map[string]int{backendfixture.Kind: 1000}
	table := newSessionTable(tableNeeds{messages: clitext.NewMessages(), compaction: policyOf(t, settings)})
	runtime := oneShotSeedRuntime{
		asked:    stubSeedDesk(t),
		persists: newPersistWrites(),
		messages: clitext.NewMessages(),
		timeout:  budget,
		sessions: table,
		publish:  emissions.record,
		backend: func(context.Context, state.Session) (backend.Backend, error) {
			return engine, nil
		},
	}
	sess := state.Session{Person: authz.LocalPersonID, Name: "seed-cut", Vendor: backendfixture.Kind, ChannelID: "channel"}
	return runOneShotSeedWithIDRuntime(context.Background(), sess, "tâche", "turn-cut", nil, runtime)
}

func TestSeedCutDuringAHistoryEditLeavesTheSessionUsable(t *testing.T) {
	engine := newHistoryEditingBackend()
	var emissions seedEmissions
	reply, err := seedWithHistoryStage(t, engine, cutSeedBudget, &emissions)
	if err != nil || reply != "reply" {
		t.Fatalf("seed = (%q, %v), want the reply the turn produced", reply, err)
	}
	if !engine.cutLanded.Load() {
		t.Fatal("the budget ran out before the history edit started, so the cut did not land inside it")
	}
	if got := engine.stored(); got != cutHistoryResult {
		t.Fatalf("history after the cut = %q, want the edit unpublished and the history as it was", got)
	}
	kinds := emissions.kinds()
	if !slices.Contains(kinds, contracts.EventCompactionFailed) {
		t.Fatalf("events = %v, want a CompactionFailed for the cut edit", kinds)
	}
	if slices.Contains(kinds, contracts.EventCompactionDone) {
		t.Fatalf("events = %v, a cut compaction must not report itself done", kinds)
	}
	reply, err = seedWithHistoryStage(t, engine, time.Minute, &emissions)
	if err != nil || reply != "reply" {
		t.Fatalf("next seed = (%q, %v), want the session to answer after the cut", reply, err)
	}
	if got := engine.stored(); got != prunedHistoryResult {
		t.Fatalf("history after the next turn = %q, want the next compaction to apply its edit", got)
	}
	if !slices.Contains(emissions.kinds(), contracts.EventCompactionDone) {
		t.Fatalf("events = %v, want the next compaction to report itself done", emissions.kinds())
	}
}
