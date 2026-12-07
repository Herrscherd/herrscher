package transcripts

import (
	"bufio"
	"io"
	"os"
	"path/filepath"
	"sync"

	"github.com/Herrscherd/herrscher/core/internal/state"
)

// Usage is the assistant side of a transcript: what the model spent over its turns.
type Usage struct {
	Turns       int
	Cost        float64
	TokensIn    int
	TokensOut   int
	CacheRead   int
	CacheCreate int
}

// Tally is the fold of a whole transcript: the spend of every entry, the assistant's usage alone, and the last things said.
type Tally struct {
	Entries   int
	StartedAt string
	Cost      float64
	Assistant Usage
	LastTs    string
	LastDone  string
	LastText  string
	LastUser  string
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
		t.LastText = entry.Text
	}
	switch entry.Role {
	case "assistant":
		if entry.Ts != "" {
			t.LastDone = entry.Ts
		}
		t.Assistant.add(entry)
	case "user":
		t.LastUser = entry.Text
	}
}

func (u *Usage) add(entry state.TranscriptEntry) {
	u.Turns++
	u.Cost += entry.Cost
	u.TokensIn += entry.TokensIn
	u.TokensOut += entry.TokensOut
	u.CacheRead += entry.CacheRead
	u.CacheCreate += entry.CacheCreate
}

// Cache is the one reader of session transcripts a daemon shares: it folds each transcript incrementally, reading only the bytes appended since the previous call, and remembers each transcript's Summary until the file changes.
type Cache struct {
	mu        sync.Mutex
	files     map[string]*fileFold
	summaries map[string]cachedSummary
}

type fileFold struct {
	mu     sync.Mutex
	info   os.FileInfo
	offset int64
	tally  Tally
}

// NewCache returns an empty Cache.
func NewCache() *Cache {
	return &Cache{files: make(map[string]*fileFold), summaries: make(map[string]cachedSummary)}
}

// Tally returns the fold of the transcript at path. Each file has its own lock, so a slow read of one transcript never blocks the others; a missing transcript folds to the zero Tally.
func (c *Cache) Tally(path string) Tally {
	if path == "" {
		return Tally{}
	}
	c.mu.Lock()
	fold, ok := c.files[path]
	if !ok {
		fold = &fileFold{}
		c.files[path] = fold
	}
	c.mu.Unlock()
	fold.mu.Lock()
	defer fold.mu.Unlock()
	return fold.advance(path)
}

func (f *fileFold) advance(path string) Tally {
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return f.forget()
	}
	defer closeLogged(root)
	file, err := root.Open(filepath.Base(path))
	if err != nil {
		return f.forget()
	}
	defer closeLogged(file)
	info, err := file.Stat()
	if err != nil {
		return f.forget()
	}
	if f.info == nil || !os.SameFile(f.info, info) || info.Size() < f.offset {
		f.reset()
	}
	f.info = info
	if _, err := file.Seek(f.offset, io.SeekStart); err != nil {
		return f.tally
	}
	reader := bufio.NewReader(file)
	for {
		line, err := reader.ReadBytes('\n')
		if err != nil {
			return f.withUnterminated(line)
		}
		f.offset += int64(len(line))
		f.tally.absorb(line)
	}
}

func (f *fileFold) withUnterminated(line []byte) Tally {
	out := f.tally
	out.absorb(line)
	return out
}

func (f *fileFold) reset() {
	f.info = nil
	f.offset = 0
	f.tally = Tally{}
}

func (f *fileFold) forget() Tally {
	f.reset()
	return Tally{}
}
