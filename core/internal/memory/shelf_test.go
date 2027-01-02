package memory_test

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"slices"
	"testing"
	"time"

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

type recallingMemory struct {
	readOnlyMemory

	nodes map[string]contractsmemory.Node
}

func (m *recallingMemory) Recall(_ context.Context, key string, _ int) (contractsmemory.Subgraph, error) {
	node, ok := m.nodes[key]
	if !ok {
		return contractsmemory.Subgraph{}, fmt.Errorf("no node at %q: %w", key, fs.ErrNotExist)
	}
	return contractsmemory.Subgraph{Root: node}, nil
}

func TestTheGlobalsCountEveryMemoryOfNoProjectBeyondTheLimit(t *testing.T) {
	held := &readOnlyMemory{found: []contractsmemory.Node{
		{Key: "agents/amy", Kind: contractsmemory.KindDecision},
		{Key: "agents/bob", Kind: contractsmemory.KindDecision},
		{Key: "projects/shop", Kind: contractsmemory.KindProject},
	}}
	listed, err := shelfOver(&heldLedger{}).List(t.Context(), held, 1)
	if err != nil || listed.Globals != 2 || listed.Total != 3 || len(listed.Memories) != 1 {
		t.Fatalf("listing = %+v, %v, want two globals among three memories, one shown", listed, err)
	}
}

func TestTodayCountsTheRecallsSinceLocalMidnightAndNotTheFuture(t *testing.T) {
	zone := time.FixedZone("hote", 3600)
	now := time.Date(2026, 12, 22, 9, 30, 0, 0, zone)
	midnight := time.Date(2026, 12, 22, 0, 0, 0, 0, zone)
	held := &readOnlyMemory{found: []contractsmemory.Node{
		{Key: "agents/amy", Kind: contractsmemory.KindDecision},
		{Key: "agents/bob", Kind: contractsmemory.KindDecision},
		{Key: "agents/cat", Kind: contractsmemory.KindDecision},
		{Key: "projects/shop", Kind: contractsmemory.KindProject},
	}}
	ledger := &heldLedger{counts: memory.Counts{
		Counted: true,
		Memories: map[string]memory.Tally{
			"agents/amy":     {Recalls: 1, Last: midnight},
			"agents/bob":     {Recalls: 1, Last: midnight.Add(-time.Nanosecond)},
			"agents/cat":     {Recalls: 2, Last: now},
			"projects/shop":  {Recalls: 1, Last: now.Add(time.Hour)},
			"agents/deleted": {Recalls: 1, Last: now},
		},
		Turns: []memory.CountedTurn{
			{ID: "inc/t1", At: midnight.Add(-time.Second)},
			{ID: "inc/t2", At: midnight},
			{ID: "inc/t3", At: now},
			{ID: "inc/t4", At: now.Add(time.Minute)},
		},
	}}
	clockAt := &clock{now: now}
	listed, err := memory.NewShelf(memory.Needs{Ledger: ledger, Now: clockAt.read, Log: slog.New(slog.DiscardHandler)}).List(t.Context(), held, 10)
	if err != nil || listed.Recalled == nil || *listed.Recalled != (memory.Today{Memories: 2, Turns: 2}) {
		t.Fatalf("listing = %+v, %v, want two memories and two turns recalled today", listed.Recalled, err)
	}
}

func TestRecalledTodayIsUnknownWithoutCountedRecalls(t *testing.T) {
	held := &readOnlyMemory{found: []contractsmemory.Node{{Key: "agents/amy", Kind: contractsmemory.KindDecision}}}
	uncounted, err := shelfOver(&heldLedger{}).List(t.Context(), held, 10)
	if err != nil || uncounted.Recalled != nil {
		t.Fatalf("listing of an orchestrator that does not count = %+v, %v, want no recalls of today", uncounted.Recalled, err)
	}
	down, err := shelfOver(&heldLedger{down: true}).List(t.Context(), held, 10)
	if err != nil || down.Recalled != nil {
		t.Fatalf("listing with the ledger down = %+v, %v, want no recalls of today", down.Recalled, err)
	}
}

func TestAMemoryIsReadWholeOnlyWhenItIsOne(t *testing.T) {
	held := &recallingMemory{nodes: map[string]contractsmemory.Node{
		"agents/amy":     {Key: "agents/amy", Kind: contractsmemory.KindDecision, Body: "Use v2 everywhere"},
		"transcripts/t1": {Key: "transcripts/t1", Kind: contractsmemory.KindTranscript, Body: "raw"},
		"agents/blank":   {Key: "agents/blank", Body: "no kind"},
	}}
	shelf := shelfOver(&heldLedger{})
	shown, err := shelf.Show(t.Context(), held, "agents/amy")
	if err != nil || shown != (memory.Shown{Key: "agents/amy", Kind: contractsmemory.KindDecision, Title: "Use v2 everywhere", Body: "Use v2 everywhere"}) {
		t.Fatalf("Show = %+v, %v, want the memory with its excerpt as title", shown, err)
	}
	for _, key := range []string{"transcripts/t1", "agents/blank", "agents/invented"} {
		if _, err := shelf.Show(t.Context(), held, key); !errors.Is(err, memory.ErrNoMemory) {
			t.Fatalf("Show %s = %v, want ErrNoMemory", key, err)
		}
	}
}
