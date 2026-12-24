package memory

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"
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

// Listing is the first memories of the catalogue. Total counts them all, and Uncounted says that the recall counts could not be read.
type Listing struct {
	Memories  []Listed
	Total     int
	Uncounted bool
}

// Truncated reports whether the catalogue holds more memories than the listing.
func (l *Listing) Truncated() bool {
	return len(l.Memories) < l.Total
}

// List returns at most limit memories of held with their recall counts. An unreadable ledger is logged and leaves the counts unknown.
func (s *Shelf) List(ctx context.Context, held contracts.Memory, limit int) (Listing, error) {
	nodes, err := held.Search(ctx, contracts.Query{Kinds: Kinds()})
	if err != nil {
		return Listing{}, err
	}
	entries := Catalogue(nodes)
	counts, err := s.needs.Ledger.Read()
	if err != nil {
		s.needs.Log.Warn("memory recall ledger unreadable: memory list shows no recall counts", "err", err)
		counts = Counts{}
	}
	listing := Listing{Memories: make([]Listed, min(limit, len(entries))), Total: len(entries), Uncounted: err != nil}
	for index := range listing.Memories {
		listing.Memories[index].Entry = entries[index]
		if tally, known := counts.Of(entries[index].Key); known {
			listing.Memories[index].Recalled = &tally
		}
	}
	return listing, nil
}

// Record keeps node in held, or answers ErrUnknownKind when nodes of its kind are not memories.
func (*Shelf) Record(ctx context.Context, held contracts.Memory, node contracts.Node) error {
	if !IsKind(node.Kind) {
		return ErrUnknownKind
	}
	return held.Record(ctx, node)
}

// Forget deletes the memory at key from held, then its recall count. A count that stays is logged and answered as ErrRecallsNotCleared.
func (s *Shelf) Forget(ctx context.Context, held contracts.Memory, key string) error {
	deleter, ok := held.(contracts.Deleter)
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
