package host

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/transcripts"

	"github.com/Herrscherd/herrscher/core/internal/testsupport/budgettest"
)

func TestMessageCountCountsOnlyUserAndAssistantMessages(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lead.jsonl")
	lines := "{\"ts\":\"2026-12-16T09:00:00Z\",\"role\":\"user\",\"text\":\"salut\"}\n" +
		"{\"ts\":\"2026-12-16T09:00:05Z\",\"role\":\"assistant\",\"text\":\"bonjour\"}\n" +
		"{\"ts\":\"2026-12-16T09:00:06Z\",\"role\":\"assistant\",\"text\":\"\"}\n" +
		"{\"ts\":\"2026-12-16T09:00:07Z\",\"role\":\"notice\",\"text\":\"avis\"}\n" +
		"{\"ts\":\"2026-12-16T09:00:08Z\",\"role\":\"system\",\"text\":\"consigne\"}\n"
	if err := os.WriteFile(path, []byte(lines), 0o600); err != nil {
		t.Fatal(err)
	}
	got := messageCount(t.Context(), transcripts.NewCache(discardLogger()), path)
	if got == nil {
		t.Fatal("messageCount = unknown, want 2 (the tool-only turn and the notice and system entries are not messages)")
	}
	if *got != 2 {
		t.Fatalf("messageCount = %d, want 2 (the tool-only turn and the notice and system entries are not messages)", *got)
	}
}

func TestMessageCountUnknownWithoutTranscript(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "absent.jsonl")
	if got := messageCount(t.Context(), transcripts.NewCache(discardLogger()), missing); got != nil {
		t.Fatalf("messageCount = %d, want unknown", *got)
	}
}

func TestMessageCountIsAbsentWhenTheBudgetEndsMidReadAndResumesExactly(t *testing.T) {
	const lines = 1000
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
	cache := transcripts.NewCache(discardLogger())
	if got := messageCount(budgettest.After(2), cache, path); got != nil {
		t.Fatalf("messageCount = %d, want unknown when the budget ends mid-transcript", *got)
	}
	got := messageCount(t.Context(), cache, path)
	if got == nil {
		t.Fatalf("messageCount after the budget was lifted = unknown, want %d", lines)
	}
	if *got != lines {
		t.Fatalf("messageCount after resuming = %d, want %d (no line counted twice or lost)", *got, lines)
	}
}

func TestMessageCountUnknownOnceTheBudgetIsSpent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lead.jsonl")
	line := "{\"ts\":\"2026-12-16T09:00:00Z\",\"role\":\"user\",\"text\":\"salut\"}\n"
	if err := os.WriteFile(path, []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if got := messageCount(ctx, transcripts.NewCache(discardLogger()), path); got != nil {
		t.Fatalf("messageCount with the budget spent = %d, want unknown", *got)
	}
}
