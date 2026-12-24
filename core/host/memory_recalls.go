package host

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/internal/atomicfile"
	"github.com/Herrscherd/herrscher/internal/filelock"
)

const (
	memoryRecallsFile         = "memory-recalls.json"
	memoryRecallFlushInterval = 30 * time.Second
	memoryRecallRetained      = 4096
	memoryRecallSeparator     = "/"
	memoryRecallTimeLayout    = time.RFC3339
	memoryRecallFileMode      = 0o600
)

type memoryRecallTally struct {
	Recalls int    `json:"recalls"`
	Last    string `json:"last,omitempty"`
}

type memoryRecallFile struct {
	Counted   bool                         `json:"counted,omitempty"`
	Memories  map[string]memoryRecallTally `json:"memories"`
	Forgotten map[string]time.Time         `json:"forgotten,omitempty"`
	Turns     []string                     `json:"turns,omitempty"`
}

type memoryRecalls struct {
	mu       sync.Mutex
	path     string
	write    func(path string, raw []byte, mode os.FileMode) error
	seen     map[string]bool
	deltas   map[string]memoryRecallDelta
	newTurns []string
	counted  bool
	log      *slog.Logger
	now      func() time.Time
}

type memoryRecallDelta struct {
	times []time.Time
}

func newMemoryRecalls(path string, log *slog.Logger) *memoryRecalls {
	recalls := &memoryRecalls{path: path, write: atomicfile.Write, seen: make(map[string]bool), deltas: make(map[string]memoryRecallDelta), log: log, now: time.Now}
	stored, err := readMemoryRecallFile(path)
	if err != nil {
		log.Warn("memory recall ledger unreadable: recall counts are unknown and the file is left untouched", "path", path, "err", err)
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
	counted, keys := recallObservation(event.Injected)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.counted = r.counted || counted
	if len(keys) == 0 {
		return
	}
	if event.TurnID == "" {
		r.log.Warn("memory recall ignored: the reply carries no turn identity, so a replay could count it twice")
		return
	}
	turn := event.SessionIncarnation + memoryRecallSeparator + event.TurnID
	if r.seen[turn] {
		return
	}
	r.seen[turn] = true
	r.newTurns = retainedLast(append(r.newTurns, turn))
	recalledAt := r.now()
	for _, key := range keys {
		delta := r.deltas[key]
		delta.times = retainedLast(append(delta.times, recalledAt))
		r.deltas[key] = delta
	}
}

func (r *memoryRecalls) forget(ctx context.Context, key string) error {
	if r == nil || r.path == "" {
		return nil
	}
	release, err := r.lockFile(ctx)
	if err != nil {
		return err
	}
	defer release()
	r.mu.Lock()
	defer r.mu.Unlock()
	stored, err := readMemoryRecallFile(r.path)
	if err != nil {
		return err
	}
	delete(stored.Memories, key)
	if stored.Forgotten == nil {
		stored.Forgotten = make(map[string]time.Time)
	}
	stored.Forgotten[key] = r.now()
	return r.writeLocked(stored)
}

func (r *memoryRecalls) flush(ctx context.Context) error {
	if r == nil || r.path == "" {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.deltas) == 0 && len(r.newTurns) == 0 && !r.counted {
		return nil
	}
	release, err := r.lockFile(ctx)
	if err != nil {
		return err
	}
	defer release()
	stored, err := readMemoryRecallFile(r.path)
	if err != nil {
		return err
	}
	if stored.Memories == nil {
		stored.Memories = make(map[string]memoryRecallTally)
	}
	stored.Counted = stored.Counted || r.counted
	for key, delta := range r.deltas {
		times := recallsAfterForget(delta.times, stored.Forgotten, key)
		if len(times) == 0 {
			continue
		}
		tally := stored.Memories[key]
		tally.Recalls += len(times)
		if at := slices.MaxFunc(times, time.Time.Compare).UTC().Format(memoryRecallTimeLayout); at > tally.Last {
			tally.Last = at
		}
		stored.Memories[key] = tally
	}
	stored.Forgotten = nil
	stored.Turns = retainedLast(append(stored.Turns, r.newTurns...))
	if err := r.writeLocked(stored); err != nil {
		return err
	}
	clear(r.deltas)
	r.newTurns = nil
	r.counted = false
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
			r.flushLogged(ctx)
		}
	}
}

func (r *memoryRecalls) flushLogged(ctx context.Context) {
	if err := r.flush(ctx); err != nil {
		r.log.Warn("memory recalls not saved; they stay pending for the next flush", "path", r.path, "err", err)
	}
}

func (r *memoryRecalls) lockFile(ctx context.Context) (func(), error) {
	dir, base := filepath.Split(r.path)
	root, err := os.OpenRoot(filepath.Clean(dir))
	if err != nil {
		return nil, err
	}
	release, err := filelock.AcquireIn(ctx, root, "."+base+".lock")
	if err != nil {
		return nil, errors.Join(err, root.Close())
	}
	return func() {
		release()
		obs.LogCleanup(root.Close())
	}, nil
}

func (r *memoryRecalls) writeLocked(stored memoryRecallFile) error {
	raw, err := json.Marshal(stored)
	if err != nil {
		return err
	}
	return r.write(r.path, raw, memoryRecallFileMode)
}

func (stored memoryRecallFile) recallOf(key string) (*int, string) {
	if !stored.Counted {
		return nil, ""
	}
	count := stored.Memories[key].Recalls
	return &count, stored.Memories[key].Last
}

func recallsAfterForget(times []time.Time, forgotten map[string]time.Time, key string) []time.Time {
	cut, ok := forgotten[key]
	if !ok {
		return times
	}
	return slices.DeleteFunc(slices.Clone(times), func(at time.Time) bool {
		return !at.After(cut)
	})
}

func retainedLast[T any](items []T) []T {
	if len(items) <= memoryRecallRetained {
		return items
	}
	return slices.Clone(items[len(items)-memoryRecallRetained:])
}

func readMemoryRecallFile(path string) (memoryRecallFile, error) {
	var stored memoryRecallFile
	if path == "" {
		return stored, nil
	}
	raw, err := os.ReadFile(filepath.Clean(path))
	if os.IsNotExist(err) {
		return stored, nil
	}
	if err != nil {
		return stored, err
	}
	if err := json.Unmarshal(raw, &stored); err != nil {
		return stored, err
	}
	return stored, nil
}

func recallObservation(parts []contracts.InjectedPart) (bool, []string) {
	var counted bool
	var keys []string
	for _, part := range parts {
		if part.Part != contracts.ContextMemory {
			continue
		}
		counted = counted || part.Items != nil
		keys = append(keys, part.Keys...)
	}
	slices.Sort(keys)
	return counted, slices.Compact(keys)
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
