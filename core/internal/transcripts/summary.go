package transcripts

import (
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/state"
)

// Summary is what a session list needs from a transcript: when it last moved, and how full the model's window was on the last turn that reported it.
type Summary struct {
	LastTs        string
	ContextTokens int
}

const summaryScanBytes = 4 << 20

// Summarize reads the newest entries of the transcript at path, at most the last summaryScanBytes, until it has both the last timestamp and the last context size.
func Summarize(log *slog.Logger, path string) Summary {
	var sum Summary
	backward(log, path, summaryScanBytes, func(entry state.TranscriptEntry) bool {
		if sum.LastTs == "" && entry.Ts != "" {
			sum.LastTs = entry.Ts
		}
		if sum.ContextTokens == 0 {
			sum.ContextTokens = entry.CtxTokens
		}
		return sum.LastTs == "" || sum.ContextTokens == 0
	})
	return sum
}

type cachedSummary struct {
	size    int64
	modTime time.Time
	sum     Summary
}

// Summary returns Summarize(path), reading the file again only when its size or modification time changed since the last call.
func (c *Cache) Summary(path string) Summary {
	info, err := os.Stat(filepath.Clean(path))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			c.Forget(path)
		}
		return Summary{}
	}
	c.mu.Lock()
	cached, ok := c.summaries[path]
	c.mu.Unlock()
	if ok && cached.size == info.Size() && cached.modTime.Equal(info.ModTime()) {
		return cached.sum
	}
	sum := Summarize(c.log, path)
	c.mu.Lock()
	c.summaries[path] = cachedSummary{size: info.Size(), modTime: info.ModTime(), sum: sum}
	c.mu.Unlock()
	return sum
}
