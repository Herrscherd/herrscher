package transcripts

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type expiringContext struct {
	context.Context
	checks int
}

func (c *expiringContext) Err() error {
	if c.checks <= 0 {
		return context.Canceled
	}
	c.checks--
	return nil
}

func TestTallyWithinGivesUpTheFoldLockWhenTheContextEnds(t *testing.T) {
	path := writeFoldTranscript(t, 10)
	cache := NewCache(quietLog())
	cache.Tally(path)
	fold := cache.files[path]
	fold.slot <- struct{}{}
	defer fold.leave()
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	type result struct {
		tally    Tally
		complete bool
	}
	done := make(chan result, 1)
	go func() {
		tally, complete := cache.TallyWithin(ctx, path)
		done <- result{tally, complete}
	}()
	select {
	case got := <-done:
		if got.complete || got.tally != (Tally{}) {
			t.Fatalf("TallyWithin with the lock held = %+v (complete %v), want the zero Tally and false", got.tally, got.complete)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("TallyWithin still waits for the fold lock after its context ended")
	}
}

func writeFoldTranscript(t *testing.T, lines int) string {
	t.Helper()
	var b strings.Builder
	for i := range lines {
		role := "user"
		if i%2 == 1 {
			role = "assistant"
		}
		fmt.Fprintf(&b, "{\"ts\":\"2026-12-16T09:00:00Z\",\"role\":%q,\"text\":\"ligne %d\"}\n", role, i)
	}
	path := filepath.Join(t.TempDir(), "lead.jsonl")
	if err := os.WriteFile(path, []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestTallyWithinStopsMidReadAndResumesWithoutDoubleCount(t *testing.T) {
	const lines = 5000
	path := writeFoldTranscript(t, lines)
	cache := NewCache(quietLog())
	partial, complete := cache.TallyWithin(&expiringContext{Context: t.Context(), checks: 3}, path)
	if complete {
		t.Fatal("complete = true after the context ended mid-read, want false")
	}
	if partial.Entries == 0 || partial.Entries >= lines {
		t.Fatalf("partial Entries = %d, want strictly between 0 and %d", partial.Entries, lines)
	}
	if fold := cache.files[path]; fold == nil || fold.offset == 0 {
		t.Fatal("fold lost its position: the next call would restart from byte zero")
	}
	got, complete := cache.TallyWithin(t.Context(), path)
	want := NewCache(quietLog()).Tally(path)
	if !complete {
		t.Fatal("complete = false with a live context, want true")
	}
	if got.Entries != lines {
		t.Fatalf("resumed Entries = %d, want %d", got.Entries, lines)
	}
	if got != want {
		t.Fatalf("resumed tally differs from a fresh fold (double counting or a lost line):\n got %+v\nwant %+v", got, want)
	}
}
