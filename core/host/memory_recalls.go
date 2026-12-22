package host

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/internal/atomicfile"
)

const (
	memoryRecallsFile         = "memory-recalls.json"
	memoryRecallFlushInterval = 30 * time.Second
	memoryRecallTurnsRetained = 4096
	memoryRecallSeparator     = "/"
	memoryRecallTimeLayout    = time.RFC3339
)

type memoryRecallTally struct {
	Recalls int    `json:"recalls"`
	Last    string `json:"last,omitempty"`
}

type memoryRecallFile struct {
	Memories map[string]memoryRecallTally `json:"memories"`
	Turns    []string                     `json:"turns,omitempty"`
}

type memoryRecallDelta struct {
	count int
	last  time.Time
}

type memoryRecalls struct {
	mu       sync.Mutex
	path     string
	write    func(path string, raw []byte, mode os.FileMode) error
	seen     map[string]bool
	deltas   map[string]memoryRecallDelta
	newTurns []string
	log      *slog.Logger
	now      func() time.Time
}

func newMemoryRecalls(path string, log *slog.Logger) *memoryRecalls {
	recalls := &memoryRecalls{path: path, write: atomicfile.Write, seen: map[string]bool{}, deltas: map[string]memoryRecallDelta{}, log: log, now: time.Now}
	stored, err := readMemoryRecallFile(path)
	if err != nil {
		log.Warn("memory recall ledger unreadable; recalls start from an empty ledger", "err", err)
		return recalls
	}
	for _, turn := range stored.Turns {
		recalls.seen[turn] = true
	}
	return recalls
}

func memoryRecallsPath(statePath string) string {
	if statePath == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(statePath), memoryRecallsFile)
}

func (r *memoryRecalls) observe(event contracts.Event) {
	if r == nil {
		return
	}
	keys := recalledMemoryKeys(event.Injected)
	if len(keys) == 0 {
		return
	}
	if event.TurnID == "" {
		r.log.Warn("memory recall ignored: the reply carries no turn identity, so a replay could count it twice")
		return
	}
	turn := event.SessionIncarnation + memoryRecallSeparator + event.TurnID
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.seen[turn] {
		return
	}
	r.seen[turn] = true
	r.newTurns = append(r.newTurns, turn)
	at := r.now()
	for _, key := range keys {
		delta := r.deltas[key]
		delta.count++
		delta.last = at
		r.deltas[key] = delta
	}
}

func (r *memoryRecalls) forget(key string) error {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.deltas, key)
	stored, err := readMemoryRecallFile(r.path)
	if err != nil {
		return err
	}
	if _, ok := stored.Memories[key]; !ok {
		return nil
	}
	delete(stored.Memories, key)
	return r.writeLocked(stored)
}

func (r *memoryRecalls) flush() error {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.deltas) == 0 && len(r.newTurns) == 0 {
		return nil
	}
	stored, err := readMemoryRecallFile(r.path)
	if err != nil {
		return err
	}
	if stored.Memories == nil {
		stored.Memories = map[string]memoryRecallTally{}
	}
	for key, delta := range r.deltas {
		tally := stored.Memories[key]
		tally.Recalls += delta.count
		if at := delta.last.UTC().Format(memoryRecallTimeLayout); at > tally.Last {
			tally.Last = at
		}
		stored.Memories[key] = tally
	}
	stored.Turns = retainedTurns(append(stored.Turns, r.newTurns...))
	if err := r.writeLocked(stored); err != nil {
		return err
	}
	clear(r.deltas)
	r.newTurns = nil
	r.seen = make(map[string]bool, len(stored.Turns))
	for _, turn := range stored.Turns {
		r.seen[turn] = true
	}
	return nil
}

func (r *memoryRecalls) run(ctx context.Context) {
	if r == nil {
		return
	}
	ticker := time.NewTicker(memoryRecallFlushInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			r.flushLogged()
		}
	}
}

func (r *memoryRecalls) flushLogged() {
	if err := r.flush(); err != nil {
		r.log.Warn("memory recalls not saved; they stay pending for the next flush", "err", err)
	}
}

func (r *memoryRecalls) writeLocked(stored memoryRecallFile) error {
	raw, err := json.Marshal(stored)
	if err != nil {
		return fmt.Errorf("encode memory recalls: %w", err)
	}
	return r.write(r.path, raw, 0o600)
}

func retainedTurns(turns []string) []string {
	if len(turns) <= memoryRecallTurnsRetained {
		return turns
	}
	return slices.Clone(turns[len(turns)-memoryRecallTurnsRetained:])
}

func readMemoryRecallFile(path string) (memoryRecallFile, error) {
	var stored memoryRecallFile
	if path == "" {
		return stored, nil
	}
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return stored, nil
	}
	if err != nil {
		return stored, fmt.Errorf("read memory recalls: %w", err)
	}
	if err := json.Unmarshal(raw, &stored); err != nil {
		return stored, fmt.Errorf("decode memory recalls: %w", err)
	}
	return stored, nil
}

func recalledMemoryKeys(parts []contracts.InjectedPart) []string {
	var keys []string
	for _, part := range parts {
		if part.Part == contracts.ContextMemory {
			keys = append(keys, part.Keys...)
		}
	}
	return keys
}

func withoutRecallKeys(parts []contracts.InjectedPart) []contracts.InjectedPart {
	if parts == nil {
		return nil
	}
	stripped := make([]contracts.InjectedPart, len(parts))
	for index, part := range parts {
		part.Keys = nil
		stripped[index] = part
	}
	return stripped
}
