package transcripts

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"sync"

	"github.com/Herrscherd/herrscher/core/internal/state"
)

const textMax = 240

const anchorBytes = 64

const foldCtxEvery = 256

// Usage is the assistant side of a transcript: what the model spent over its turns.
type Usage struct {
	Turns       int
	ToolCalls   int
	Cost        float64
	TokensIn    int
	TokensOut   int
	CacheRead   int
	CacheCreate int
}

// Tally is the fold of a whole transcript: the spend of every entry, the assistant's usage alone, and the last things said.
type Tally struct {
	Entries     int
	StartedAt   string
	Cost        float64
	Assistant   Usage
	Messages    int
	LastTs      string
	LastDone    string
	LastText    string
	FirstUser   string
	LastUser    string
	LastReply   string
	LastReplyAt string
	LastTurnMs  int
	BusyMs      int
	Status      state.AgentStatus
	lastTurn    string
}

func (t *Tally) absorb(line []byte) {
	if entry, ok := parseEntry(line); ok {
		t.apply(entry)
	}
}

func (t *Tally) apply(entry state.TranscriptEntry) {
	if t.Entries == 0 {
		t.StartedAt = entry.Ts
	}
	t.Entries++
	t.Cost += entry.Cost
	if entry.Ts != "" {
		t.LastTs = entry.Ts
	}
	if entry.Text != "" {
		t.LastText = clipText(entry.Text)
	}
	if entry.Kind == state.KindTurnInterrupted {
		t.Status = state.AgentInterrupted
	}
	switch entry.Role {
	case "assistant":
		if entry.Ts != "" {
			t.LastDone = entry.Ts
		}
		if shown := entry.ShownText(); shown != "" {
			t.Messages++
			t.LastReply = clipText(shown)
			t.LastReplyAt = entry.Ts
		}
		t.foldTurnDuration(entry)
		t.BusyMs += entry.DurMs
		t.Assistant.add(entry)
		t.Status = state.AgentReplied
	case "user":
		t.Messages++
		t.LastUser = clipText(entry.Text)
		if t.FirstUser == "" {
			t.FirstUser = clipText(entry.Text)
		}
		t.Status = state.AgentOpen
	}
}

func (t *Tally) foldTurnDuration(entry state.TranscriptEntry) {
	if entry.TurnID != t.lastTurn {
		t.lastTurn = entry.TurnID
		t.LastTurnMs = 0
	}
	t.LastTurnMs += entry.DurMs
}

func clipText(text string) string {
	runes := []rune(text)
	if len(runes) > textMax {
		return string(runes[:textMax])
	}
	return text
}

func (u *Usage) add(entry state.TranscriptEntry) {
	u.Turns++
	u.ToolCalls += len(entry.Tools)
	u.Cost += entry.Cost
	u.TokensIn += entry.TokensIn
	u.TokensOut += entry.TokensOut
	u.CacheRead += entry.CacheRead
	u.CacheCreate += entry.CacheCreate
}

// Cache is the one reader of session transcripts a daemon shares: it folds each transcript incrementally, reading only the bytes appended since the previous call, and remembers each transcript's Summary until the file changes.
type Cache struct {
	log       *slog.Logger
	mu        sync.Mutex
	files     map[string]*fileFold
	summaries map[string]cachedSummary
}

type fileFold struct {
	slot   chan struct{}
	info   os.FileInfo
	offset int64
	anchor []byte
	tally  Tally
}

// NewCache returns an empty Cache.
func NewCache(log *slog.Logger) *Cache {
	return &Cache{log: log, files: make(map[string]*fileFold), summaries: make(map[string]cachedSummary)}
}

// Tally returns the fold of the transcript at path. Each file has its own lock, so a slow read of one transcript never blocks the others; a missing transcript folds to the zero Tally and is forgotten.
func (c *Cache) Tally(path string) Tally {
	tally, _ := c.tallyWithin(unbounded{}, path)
	return tally
}

// TallyWithin is Tally bounded by ctx: when ctx ends mid-read it returns the partial fold and false, and the next call resumes from the bytes it did not reach.
func (c *Cache) TallyWithin(ctx context.Context, path string) (Tally, bool) {
	return c.tallyWithin(ctx, path)
}

type foldBudget interface {
	Done() <-chan struct{}
	Err() error
}

type unbounded struct{}

func (unbounded) Done() <-chan struct{} { return nil }

func (unbounded) Err() error { return nil }

func (c *Cache) tallyWithin(budget foldBudget, path string) (Tally, bool) {
	if path == "" {
		return Tally{}, true
	}
	c.mu.Lock()
	fold, ok := c.files[path]
	if !ok {
		fold = &fileFold{slot: make(chan struct{}, 1)}
		c.files[path] = fold
	}
	c.mu.Unlock()
	if !fold.enter(budget) {
		return Tally{}, false
	}
	tally, gone, complete := fold.advance(budget, c.log, path)
	fold.leave()
	if gone {
		c.drop(path, fold)
	}
	return tally, complete
}

// Forget drops everything the cache holds about the transcript at path. The daemon calls it when a session's transcript is removed.
func (c *Cache) Forget(path string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.files, path)
	delete(c.summaries, path)
}

func (c *Cache) drop(path string, fold *fileFold) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.files[path] == fold {
		delete(c.files, path)
	}
}

func (f *fileFold) enter(budget foldBudget) bool {
	select {
	case f.slot <- struct{}{}:
		return true
	case <-budget.Done():
		return false
	}
}

func (f *fileFold) leave() {
	<-f.slot
}

func (f *fileFold) advance(budget foldBudget, log *slog.Logger, path string) (Tally, bool, bool) {
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return f.fail(err)
	}
	defer state.CloseLogged(log, root)
	file, err := root.Open(filepath.Base(path))
	if err != nil {
		return f.fail(err)
	}
	defer state.CloseLogged(log, file)
	info, err := file.Stat()
	if err != nil {
		return f.fail(err)
	}
	if f.info == nil || !os.SameFile(f.info, info) || info.Size() < f.offset || !f.anchorHolds(file) {
		f.reset()
	}
	f.info = info
	if _, err := file.Seek(f.offset, io.SeekStart); err != nil {
		return f.tally, false, false
	}
	reader := bufio.NewReader(file)
	for lines := 0; ; lines++ {
		if lines%foldCtxEvery == 0 && budget.Err() != nil {
			return f.tally, false, false
		}
		line, err := reader.ReadBytes('\n')
		if err != nil {
			return f.withUnterminated(line), false, true
		}
		f.offset += int64(len(line))
		f.extendAnchor(line)
		f.tally.absorb(line)
	}
}

func (f *fileFold) withUnterminated(line []byte) Tally {
	out := f.tally
	out.absorb(line)
	return out
}

func (f *fileFold) anchorHolds(file *os.File) bool {
	buf := make([]byte, len(f.anchor))
	read, err := file.ReadAt(buf, f.offset-int64(len(f.anchor)))
	if err != nil && !errors.Is(err, io.EOF) {
		return false
	}
	return read == len(buf) && bytes.Equal(buf, f.anchor)
}

func (f *fileFold) extendAnchor(line []byte) {
	if len(line) >= anchorBytes {
		f.anchor = append(f.anchor[:0], line[len(line)-anchorBytes:]...)
		return
	}
	if over := len(f.anchor) + len(line) - anchorBytes; over > 0 {
		kept := copy(f.anchor, f.anchor[over:])
		f.anchor = f.anchor[:kept]
	}
	f.anchor = append(f.anchor, line...)
}

func (f *fileFold) reset() {
	f.info = nil
	f.offset = 0
	f.anchor = nil
	f.tally = Tally{}
}

func (f *fileFold) fail(err error) (Tally, bool, bool) {
	f.reset()
	return Tally{}, errors.Is(err, fs.ErrNotExist), true
}
