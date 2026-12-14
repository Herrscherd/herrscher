package state

import (
	"fmt"
	"log/slog"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
)

func TestConcurrentAppendsAcrossCompactionLoseNoEntry(t *testing.T) {
	log := slog.New(slog.DiscardHandler)
	path := filepath.Join(t.TempDir(), "session.jsonl")
	fillPastCompaction(t, log, path)

	const writers = 12
	const perWriter = 60
	var wg sync.WaitGroup
	for writer := range writers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			appendTaggedEntries(t, log, path, writer, perWriter)
		}()
	}
	wg.Wait()

	assertNoGapPerWriter(t, ReadTranscript(log, path, 0), perWriter)
}

func fillPastCompaction(t *testing.T, log *slog.Logger, path string) {
	t.Helper()
	bulk := strings.Repeat("b", 16<<10)
	for range 300 {
		if err := AppendTranscript(log, path, TranscriptEntry{Role: "filler", Text: bulk}); err != nil {
			t.Fatal(err)
		}
	}
}

func appendTaggedEntries(t *testing.T, log *slog.Logger, path string, writer, count int) {
	t.Helper()
	text := strings.Repeat("w", 16<<10)
	for seq := range count {
		entry := TranscriptEntry{Role: "user", Text: text, TurnID: fmt.Sprintf("%d:%d", writer, seq)}
		if err := AppendTranscript(log, path, entry); err != nil {
			t.Error(err)
			return
		}
	}
}

func assertNoGapPerWriter(t *testing.T, entries []TranscriptEntry, perWriter int) {
	t.Helper()
	next := make(map[int]int)
	for index := range entries {
		writer, seq, ok := parseTurnTag(entries[index].TurnID)
		if !ok {
			continue
		}
		if want, seen := next[writer]; seen && seq != want {
			t.Fatalf("writer %d lost entries: survivor %d follows %d", writer, seq, want-1)
		}
		next[writer] = seq + 1
	}
	for writer, end := range next {
		if end != perWriter {
			t.Fatalf("writer %d lost its newest entries: last survivor %d, want %d", writer, end-1, perWriter-1)
		}
	}
}

func parseTurnTag(tag string) (int, int, bool) {
	writerText, seqText, found := strings.Cut(tag, ":")
	if !found {
		return 0, 0, false
	}
	writer, err := strconv.Atoi(writerText)
	if err != nil {
		return 0, 0, false
	}
	seq, err := strconv.Atoi(seqText)
	if err != nil {
		return 0, 0, false
	}
	return writer, seq, true
}
