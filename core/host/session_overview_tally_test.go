package host

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

type overviewExpiringContext struct {
	context.Context
	checks int
}

func (c *overviewExpiringContext) Err() error {
	if c.checks <= 0 {
		return context.Canceled
	}
	c.checks--
	return nil
}

func writeOverviewTranscript(t *testing.T, lines int) string {
	t.Helper()
	var b strings.Builder
	for i := range lines {
		fmt.Fprintf(&b, "{\"ts\":\"2026-12-16T09:00:00Z\",\"role\":\"user\",\"text\":\"ligne %d\"}\n", i)
	}
	path := filepath.Join(t.TempDir(), "lead.jsonl")
	if err := os.WriteFile(path, []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestOverviewTallyIsZeroWhenItsBudgetEndsMidRead(t *testing.T) {
	const lines = 1000
	path := writeOverviewTranscript(t, lines)
	cache := transcripts.NewCache(slog.New(slog.DiscardHandler))
	if got := transcriptTally(t.Context(), cache, path); got.Entries != lines {
		t.Fatalf("transcriptTally with a live context: Entries = %d, want %d", got.Entries, lines)
	}
	cold := transcripts.NewCache(slog.New(slog.DiscardHandler))
	if got := transcriptTally(&overviewExpiringContext{Context: t.Context(), checks: 2}, cold, path); got != (transcripts.Tally{}) {
		t.Fatalf("transcriptTally with the budget ending mid-read: Entries = %d, want the zero Tally so no partial cost or state is shown", got.Entries)
	}
}
