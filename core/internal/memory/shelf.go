package memory

import (
	"context"
	"errors"
	"io/fs"

	"github.com/Herrscherd/herrscher-contracts/memory"
)

// Shelf keeps the memories of a backend and their recall counts together.
type Shelf struct {
	needs Needs
}

// NewShelf returns the shelf whose recall counts are in the ledger of needs.
func NewShelf(needs Needs) *Shelf {
	return &Shelf{needs: needs}
}

// Listed is one memory of a listing. Recalled is nil when its recall count is unknown.
type Listed struct {
	Entry

	Recalled *Tally
}

// Listing is the first memories of the catalogue. Total counts them all, Globals those that belong to no project, and Recalled what was recalled today, nil when the recall counts are not known.
type Listing struct {
	Memories  []Listed
	Total     int
	Globals   int
	Uncounted bool
	Recalled  *Today
}

// Shown is one memory read whole, its Title falling back on its body as in a listing.
type Shown struct {
	Key   string
	Kind  memory.NodeKind
	Title string
	Body  string
}

// Truncated reports whether the catalogue holds more memories than the listing.
func (l *Listing) Truncated() bool {
	return len(l.Memories) < l.Total
}

// List returns at most limit memories of held with their recall counts. An unreadable ledger is logged and leaves the counts unknown.
func (s *Shelf) List(ctx context.Context, held memory.Memory, limit int) (Listing, error) {
	nodes, err := held.Search(ctx, memory.Query{Kinds: Kinds()})
	if err != nil {
		return Listing{}, err
	}
	entries := Catalogue(nodes)
	counts, readable := s.counts()
	listing := Listing{Memories: make([]Listed, min(limit, len(entries))), Total: len(entries), Globals: globalsOf(entries), Uncounted: !readable}
	for index := range listing.Memories {
		listing.Memories[index].Entry = entries[index]
		if tally, known := counts.Of(entries[index].Key); known {
			listing.Memories[index].Recalled = &tally
		}
	}
	if counts.Counted {
		today := counts.today(entries, s.needs.Now())
		listing.Recalled = &today
	}
	return listing, nil
}

func (s *Shelf) counts() (Counts, bool) {
	counts, err := s.needs.Ledger.Read()
	if err != nil {
		s.needs.Log.Warn("memory recall ledger unreadable: memory list shows no recall counts", "err", err)
		return Counts{}, false
	}
	return counts, true
}

// Show returns the memory at key of held, or ErrNoMemory when no memory lies under it, which a node of another kind never does.
func (*Shelf) Show(ctx context.Context, held memory.Memory, key string) (Shown, error) {
	subgraph, err := held.Recall(ctx, key, 0)
	if errors.Is(err, fs.ErrNotExist) {
		return Shown{}, ErrNoMemory
	}
	if err != nil {
		return Shown{}, err
	}
	node := &subgraph.Root
	if !IsKind(node.Kind) {
		return Shown{}, ErrNoMemory
	}
	return Shown{Key: node.Key, Kind: node.Kind, Title: titleOf(node), Body: node.Body}, nil
}

func globalsOf(entries []Entry) int {
	globals := 0
	for index := range entries {
		if entries[index].Scope != ScopeProject {
			globals++
		}
	}
	return globals
}

// Record keeps node in held, or answers ErrUnknownKind when nodes of its kind are not memories.
func (*Shelf) Record(ctx context.Context, held memory.Memory, node memory.Node) error {
	if !IsKind(node.Kind) {
		return ErrUnknownKind
	}
	return held.Record(ctx, node)
}

// Forget deletes the memory at key from held, then its recall count. A count that stays is logged and answered as ErrRecallsNotCleared.
func (s *Shelf) Forget(ctx context.Context, held memory.Memory, key string) error {
	deleter, ok := held.(memory.Deleter)
	if !ok {
		return ErrForgetUnsupported
	}
	if err := deleter.Delete(ctx, key); err != nil {
		return err
	}
	forgottenAt := s.needs.Now()
	err := s.needs.Ledger.Change(ctx, func(counts *Counts) { counts.Forget(key, forgottenAt) })
	if err != nil {
		s.needs.Log.Error("memory forgotten but its recall count not cleared", "key", key, "err", err)
		return ErrRecallsNotCleared
	}
	return nil
}
