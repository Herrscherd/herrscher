// Package transcripts reads session transcripts without re-reading them whole: views that need only the end, a summary or a running total share one incremental fold per file.
package transcripts

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"slices"

	"github.com/Herrscherd/herrscher/core/internal/state"
)

const initialWindowBytes = 64 << 10

// Last returns the newest limit entries of the transcript at path in file order, the same entries state.ReadTranscript(path, limit) returns.
func Last(log *slog.Logger, path string, limit int) []state.TranscriptEntry {
	entries, _ := LastMatching(log, path, limit, func(state.TranscriptEntry) bool { return true })
	return entries
}

// LastMatching returns the newest limit entries that keep accepts, in file order (every match when limit is 0), and how many unreadable lines the scanned tail held.
func LastMatching(log *slog.Logger, path string, limit int, keep func(state.TranscriptEntry) bool) ([]state.TranscriptEntry, int) {
	var newest []state.TranscriptEntry
	unreadable := backward(log, path, math.MaxInt64, func(entry state.TranscriptEntry) bool {
		if keep(entry) {
			newest = append(newest, entry)
		}
		return limit <= 0 || len(newest) < limit
	})
	slices.Reverse(newest)
	return newest, unreadable
}

func backward(log *slog.Logger, path string, maxWindow int64, yield func(state.TranscriptEntry) bool) int {
	yielded := 0
	window := min(initialWindowBytes, maxWindow)
	for {
		entries, unreadable, whole := tailEntries(log, path, window)
		for idx := len(entries) - 1 - yielded; idx >= 0; idx-- {
			if !yield(entries[idx]) {
				return unreadable
			}
		}
		yielded = len(entries)
		if whole || window >= maxWindow {
			return unreadable
		}
		window = min(window+window, maxWindow)
	}
}

func tailEntries(log *slog.Logger, path string, window int64) ([]state.TranscriptEntry, int, bool) {
	file, err := os.Open(filepath.Clean(path))
	if err != nil {
		return nil, 0, true
	}
	defer state.CloseLogged(log, file)
	info, err := file.Stat()
	if err != nil {
		return nil, 0, true
	}
	start := max(info.Size()-window, 0)
	buf := make([]byte, info.Size()-start)
	if _, err := file.ReadAt(buf, start); err != nil && !errors.Is(err, io.EOF) {
		return nil, 0, true
	}
	lines := bytes.Split(buf, []byte{'\n'})
	if start > 0 {
		lines = lines[1:]
	}
	var entries []state.TranscriptEntry
	unreadable := 0
	for _, line := range lines {
		entry, ok := parseEntry(line)
		switch {
		case ok:
			entries = append(entries, entry)
		case len(bytes.TrimSpace(line)) > 0:
			unreadable++
		}
	}
	return entries, unreadable, start == 0
}

func parseEntry(line []byte) (state.TranscriptEntry, bool) {
	trimmed := bytes.TrimSpace(line)
	if len(trimmed) == 0 {
		return state.TranscriptEntry{}, false
	}
	var entry state.TranscriptEntry
	if json.Unmarshal(trimmed, &entry) != nil {
		return state.TranscriptEntry{}, false
	}
	return entry, true
}
