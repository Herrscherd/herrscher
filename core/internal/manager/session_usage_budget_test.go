package manager

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/state"
)

type usageExpiringContext struct {
	context.Context
	checks int
}

func (c *usageExpiringContext) Err() error {
	if c.checks <= 0 {
		return context.Canceled
	}
	c.checks--
	return nil
}

func writeUsageReplies(t *testing.T, path string, lines int) {
	t.Helper()
	var body string
	for i := range lines {
		body += fmt.Sprintf("{\"ts\":\"2026-12-16T09:00:00Z\",\"role\":\"assistant\",\"text\":\"reponse %d\",\"cost\":0.01}\n", i)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestSessionUsageIsFlaggedIncompleteWhenItsBudgetEndsMidRead(t *testing.T) {
	const lines = 1000
	h, _, _, _, _, st := newTestHandler(t, "category")
	if err := st.AddSessionInSlot(state.Session{Person: state.LocalPersonID, Name: "lead", Worktree: filepath.Join(t.TempDir(), "lead")}, nil); err != nil {
		t.Fatal(err)
	}
	path := state.TranscriptPath(h.PartDir(), "lead")
	writeUsageReplies(t, path, lines)

	live := sessionJSON{Name: "lead"}
	h.attachUsage(t.Context(), &live)
	if live.Usage == nil || live.UsageIncomplete {
		t.Fatalf("attachUsage with a live context = usage %v, incomplete %t, want usage and complete", live.Usage, live.UsageIncomplete)
	}

	h.folds.Forget(path)
	cold := sessionJSON{Name: "lead"}
	h.attachUsage(&usageExpiringContext{Context: t.Context(), checks: 2}, &cold)
	if cold.Usage != nil || !cold.UsageIncomplete {
		t.Fatalf("attachUsage with the budget ending mid-read = usage %+v, incomplete %t, want no usage and incomplete", cold.Usage, cold.UsageIncomplete)
	}
}
