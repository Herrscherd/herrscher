package memory

import (
	"context"
	"log/slog"
	"slices"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

const (
	flushInterval = 30 * time.Second
	turnSeparator = "/"
)

// Ledger keeps the counts across restarts and processes. Change applies edit to the counts as they are kept and saves the result, one caller at a time.
type Ledger interface {
	Read() (Counts, error)
	Change(ctx context.Context, edit func(*Counts)) error
}

// Needs is everything the recalls and the shelf are built from.
type Needs struct {
	Ledger Ledger
	Now    func() time.Time
	Log    *slog.Logger
}

// Recalls counts the memories each turn recalls, once per turn even when the turn is replayed. A nil Recalls counts nothing.
type Recalls struct {
	needs   Needs
	mu      sync.Mutex
	seen    map[string]bool
	pending pending
}

type pending struct {
	counted bool
	recalls map[string][]time.Time
	turns   []CountedTurn
	used    *int
}

func (p *pending) empty() bool {
	return !p.counted && len(p.recalls) == 0 && len(p.turns) == 0 && p.used == nil
}

// New returns the recalls that continue what the ledger of needs holds. An unreadable ledger is logged and left as it is.
func New(needs Needs) *Recalls {
	recalls := &Recalls{needs: needs}
	kept, err := needs.Ledger.Read()
	if err != nil {
		needs.Log.Warn("memory recall ledger unreadable: recall counts are unknown and the file is left untouched", "err", err)
	}
	recalls.remember(kept.Turns)
	return recalls
}

func (r *Recalls) remember(turns []CountedTurn) {
	r.seen = make(map[string]bool, len(turns))
	for _, turn := range turns {
		r.seen[turn.ID] = true
	}
	r.pending = pending{recalls: make(map[string][]time.Time)}
}

// Observe counts the memories that the turn answered by reply recalled.
func (r *Recalls) Observe(event contracts.Event) {
	if r == nil {
		return
	}
	reply, isReply := event.Body.(contracts.ReplyEvent)
	if !isReply {
		return
	}
	block := memoryBlockOf(reply.Injected)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.pending.counted = r.pending.counted || block.counted
	if !block.received() {
		return
	}
	if event.TurnID == "" {
		r.needs.Log.Warn("memory recall ignored: the reply carries no turn identity, so a replay could count it twice")
		return
	}
	turn := event.SessionIncarnation + turnSeparator + event.TurnID
	if r.seen[turn] {
		return
	}
	r.seen[turn] = true
	r.pending.used = &block.tokens
	if len(block.keys) == 0 {
		return
	}
	moment := r.needs.Now()
	r.pending.turns = lastOf(append(r.pending.turns, CountedTurn{ID: turn, At: moment}))
	for _, key := range block.keys {
		r.pending.recalls[key] = lastOf(append(r.pending.recalls[key], moment))
	}
}

// Flush saves what was observed since the last flush. What a failed flush could not save waits for the next one.
func (r *Recalls) Flush(ctx context.Context) error {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.pending.empty() {
		return nil
	}
	var turns []CountedTurn
	err := r.needs.Ledger.Change(ctx, func(counts *Counts) {
		counts.add(r.pending)
		turns = counts.Turns
	})
	if err != nil {
		return err
	}
	r.remember(turns)
	return nil
}

// Run flushes the recalls at a steady pace until ctx ends.
func (r *Recalls) Run(ctx context.Context) {
	if r == nil {
		return
	}
	ticker := time.NewTicker(flushInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			r.FlushLogged(ctx)
		}
	}
}

// FlushLogged is Flush for a caller that has nobody to tell of a failure.
func (r *Recalls) FlushLogged(ctx context.Context) {
	if err := r.Flush(ctx); err != nil {
		r.needs.Log.Warn("memory recalls not saved; they stay pending for the next flush", "err", err)
	}
}

type memoryBlock struct {
	counted bool
	keys    []string
	tokens  int
}

func memoryBlockOf(parts []contracts.InjectedPart) memoryBlock {
	var block memoryBlock
	for index := range parts {
		if parts[index].Part != contracts.ContextMemory {
			continue
		}
		block.counted = block.counted || parts[index].Items != nil
		block.keys = append(block.keys, parts[index].Keys...)
		block.tokens += parts[index].Tokens
	}
	slices.Sort(block.keys)
	block.keys = slices.Compact(block.keys)
	return block
}

func (b memoryBlock) received() bool {
	return b.tokens > 0 || len(b.keys) > 0
}

// WithoutKeys returns parts without the keys of the memories they carry.
func WithoutKeys(parts []contracts.InjectedPart) []contracts.InjectedPart {
	stripped := slices.Clone(parts)
	for index := range stripped {
		stripped[index].Keys = nil
	}
	return stripped
}
