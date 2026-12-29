package memory_test

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"testing"

	contractsmemory "github.com/Herrscherd/herrscher-contracts/memory"
	"github.com/Herrscherd/herrscher/core/internal/memory"
)

type readOnlyMemory struct {
	contractsmemory.Memory

	found    []contractsmemory.Node
	recorded []string
}

func (m *readOnlyMemory) Search(context.Context, contractsmemory.Query) ([]contractsmemory.Node, error) {
	return m.found, nil
}

func (m *readOnlyMemory) Record(_ context.Context, node contractsmemory.Node) error {
	m.recorded = append(m.recorded, node.Key)
	return nil
}

type erasableMemory struct {
	readOnlyMemory

	refusal error
	deleted []string
}

func (m *erasableMemory) Delete(_ context.Context, key string) error {
	if m.refusal != nil {
		return m.refusal
	}
	m.deleted = append(m.deleted, key)
	return nil
}

func shelfOver(ledger *heldLedger) *memory.Shelf {
	return memory.NewShelf(memory.Needs{Ledger: ledger, Now: morning().read, Log: slog.New(slog.DiscardHandler)})
}

func TestTheListIsCutOnceFilteredAndCarriesTheCounts(t *testing.T) {
	held := &readOnlyMemory{found: []contractsmemory.Node{
		{Key: "agents/amy/skills/greet", Kind: contractsmemory.KindSkill},
		{Key: "projects/shop", Kind: contractsmemory.KindProject},
		{Key: "orgs/acme", Kind: contractsmemory.KindOrganization},
		{Key: "agents/bob", Kind: contractsmemory.KindDecision},
	}}
	ledger := &heldLedger{counts: memory.Counts{Counted: true, Memories: map[string]memory.Tally{"agents/bob": {Recalls: 3}}}}
	listed, err := shelfOver(ledger).List(t.Context(), held, 1)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if listed.Total != 2 || len(listed.Memories) != 1 || !listed.Truncated() || listed.Uncounted {
		t.Fatalf("listing = %+v, want the first of two memories", listed)
	}
	if first := listed.Memories[0]; first.Key != "agents/bob" || first.Recalled == nil || first.Recalled.Recalls != 3 {
		t.Fatalf("first = %+v, want agents/bob recalled 3 times", first)
	}
}

func TestAnUnreadableLedgerLeavesTheCountsUnknown(t *testing.T) {
	held := &readOnlyMemory{found: []contractsmemory.Node{{Key: "agents/bob", Kind: contractsmemory.KindDecision}}}
	listed, err := shelfOver(&heldLedger{down: true}).List(t.Context(), held, 10)
	if err != nil || !listed.Uncounted || len(listed.Memories) != 1 || listed.Memories[0].Recalled != nil {
		t.Fatalf("listing = %+v, %v, want the memory with an unknown count", listed, err)
	}
}

func TestOnlyAMemoryKindIsRecorded(t *testing.T) {
	held, shelf := &readOnlyMemory{}, shelfOver(&heldLedger{})
	if err := shelf.Record(t.Context(), held, contractsmemory.Node{Key: "a", Kind: "skill"}); !errors.Is(err, memory.ErrUnknownKind) {
		t.Fatalf("Record of a skill = %v, want ErrUnknownKind", err)
	}
	if err := shelf.Record(t.Context(), held, contractsmemory.Node{Key: "b", Kind: contractsmemory.KindDecision}); err != nil {
		t.Fatalf("Record of a decision: %v", err)
	}
	if !slices.Equal(held.recorded, []string{"b"}) {
		t.Fatalf("recorded = %v, want b alone", held.recorded)
	}
}

func TestForgettingClearsTheCountOnlyOnceTheMemoryIsDeleted(t *testing.T) {
	ledger := &heldLedger{counts: memory.Counts{Counted: true, Memories: map[string]memory.Tally{"a": {Recalls: 2}}}}
	shelf := shelfOver(ledger)
	if err := shelf.Forget(t.Context(), &readOnlyMemory{}, "a"); !errors.Is(err, memory.ErrForgetUnsupported) {
		t.Fatalf("Forget on a backend that cannot delete = %v", err)
	}
	held := &erasableMemory{refusal: errLedgerDown}
	if err := shelf.Forget(t.Context(), held, "a"); !errors.Is(err, errLedgerDown) || ledger.recallsOf("a") != 2 {
		t.Fatalf("Forget refused by the backend = %v with %d recalls, want the count kept", err, ledger.recallsOf("a"))
	}
	held.refusal = nil
	if err := shelf.Forget(t.Context(), held, "a"); err != nil || ledger.recallsOf("a") != 0 {
		t.Fatalf("Forget = %v with %d recalls, want none", err, ledger.recallsOf("a"))
	}
	if err := shelf.Forget(t.Context(), held, "never-recalled"); err != nil || ledger.recallsOf("never-recalled") != 0 {
		t.Fatalf("Forget of a memory never recalled = %v", err)
	}
	ledger.down = true
	if err := shelf.Forget(t.Context(), held, "a"); !errors.Is(err, memory.ErrRecallsNotCleared) {
		t.Fatalf("Forget with the ledger down = %v, want ErrRecallsNotCleared", err)
	}
}
