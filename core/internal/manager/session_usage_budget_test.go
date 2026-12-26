package manager

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/protocol"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/budgettest"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

const firstReplyTs = "2026-12-16T09:00:00Z"

func writeUsageReplies(t *testing.T, path string, lines int) {
	t.Helper()
	var body strings.Builder
	for i := range lines {
		fmt.Fprintf(&body, "{\"ts\":\""+firstReplyTs+"\",\"role\":\"assistant\",\"text\":\"réponse %d\",\"cost\":0.01}\n", i)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body.String()), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestSessionUsageIsFlaggedIncompleteWhenItsBudgetEndsMidRead(t *testing.T) {
	const lines = 1000
	h, _, _, _, _, st := newTestHandler(t, "category")
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "lead", Worktree: filepath.Join(t.TempDir(), "lead")}, nil); err != nil {
		t.Fatal(err)
	}
	path := transcripts.Path(h.PartDir(), "lead")
	writeUsageReplies(t, path, lines)

	live := protocol.SessionRow{Name: "lead"}
	h.attachUsage(t.Context(), &live)
	if live.Usage == nil || live.UsageIncomplete {
		t.Fatalf("attachUsage with a live context = usage %v, incomplete %t, want usage and complete", live.Usage, live.UsageIncomplete)
	}
	if live.LaunchedAt != firstReplyTs {
		t.Fatalf("attachUsage with a live context launchedAt = %q, want %q", live.LaunchedAt, firstReplyTs)
	}

	h.folds.Forget(path)
	cold := protocol.SessionRow{Name: "lead"}
	h.attachUsage(budgettest.After(2), &cold)
	if cold.Usage != nil || !cold.UsageIncomplete {
		t.Fatalf("attachUsage with the budget ending mid-read = usage %+v, incomplete %t, want no usage and incomplete", cold.Usage, cold.UsageIncomplete)
	}
	if cold.LaunchedAt != "" && cold.LaunchedAt != firstReplyTs {
		t.Fatalf("attachUsage with the budget ending mid-read launchedAt = %q, want empty or %q", cold.LaunchedAt, firstReplyTs)
	}
}
