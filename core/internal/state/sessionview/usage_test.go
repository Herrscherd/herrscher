package sessionview_test

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/protocol"
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/budgettest"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
	"github.com/Herrscherd/herrscher/core/timeline"
)

const firstReplyTs = "2026-12-16T09:00:00Z"

func usageIn(t *testing.T, row protocol.SessionRow) protocol.SessionUsage {
	t.Helper()
	if row.Usage == nil {
		t.Fatalf("row %q carries no usage", row.Name)
	}
	return *row.Usage
}

func TestTheUsageOfASessionSumsItsReplies(t *testing.T) {
	built := newRig(t, state.Session{Name: "alpha"})
	built.said(
		t, "alpha",
		transcripts.Entry{Ts: "2026-07-26T00:00:00Z", Role: "user", Text: "build a tower"},
		transcripts.Entry{
			Ts: "2026-07-26T00:00:05Z", Role: "assistant", Text: "done", Cost: 0.02, TokensIn: 30, TokensOut: 55,
			CacheRead: 12, CacheCreate: 3, DurMs: 4200,
		},
		transcripts.Entry{Ts: "2026-07-26T00:01:00Z", Role: "user", Text: "now add a door"},
		transcripts.Entry{
			Ts: "2026-07-26T00:01:08Z", Role: "assistant", Text: "ok", Cost: 0.03, TokensIn: 40, TokensOut: 60,
			CacheRead: 5, CacheCreate: 1, DurMs: 8000,
		},
	)
	row := built.row(t, "alpha")
	used := usageIn(t, row)
	if used.Turns != 2 || used.TokensOut != 115 || used.TokensIn != 70 || used.CacheRead != 17 || used.CacheCreate != 4 {
		t.Fatalf("usage = %+v, want the two replies summed", used)
	}
	if math.Abs(used.Cost-0.05) > 0.001 {
		t.Fatalf("cost = %v, want 0.05", used.Cost)
	}
	if used.StartedAt != "2026-07-26T00:00:00Z" || used.LastReplyAt != "2026-07-26T00:01:08Z" {
		t.Fatalf("started at %q, last reply at %q, want the first entry and the last reply", used.StartedAt, used.LastReplyAt)
	}
	if row.Task != "now add a door" {
		t.Fatalf("task = %q, want the last user text", row.Task)
	}
}

func subagentAtWork(t *testing.T) *rig {
	t.Helper()
	built := newRig(t, state.Session{Name: "inventaire-tui", Parent: "lead"})
	built.said(
		t, "inventaire-tui",
		transcripts.Entry{Ts: "2026-07-26T14:03:00Z", Role: "user", Text: "liste les messages", TurnID: "t1"},
		transcripts.Entry{
			Ts: "2026-07-26T14:03:04Z", Role: "assistant", Text: "je lis le client", TurnID: "t1", DurMs: 4000,
			Tools: []timeline.Call{
				{Tool: "read", State: contracts.ToolCallSucceeded},
				{Tool: "grep", State: contracts.ToolCallSucceeded},
			},
		},
		transcripts.Entry{Ts: "2026-07-26T14:05:00Z", Role: "user", Text: "regarde aussi le web", TurnID: "t2"},
		transcripts.Entry{
			Ts: "2026-07-26T14:05:10Z", Role: "assistant", Text: "six dans le TUI, huit dans le web", TurnID: "t2", DurMs: 3000,
			Tools: []timeline.Call{{Tool: "read", State: contracts.ToolCallSucceeded}},
		},
		transcripts.Entry{Ts: "2026-07-26T14:05:20Z", Role: "assistant", TurnID: "t2", DurMs: 5000},
	)
	return built
}

func TestTheUsageOfASubagentSummarisesItsWork(t *testing.T) {
	used := usageIn(t, subagentAtWork(t).row(t, "inventaire-tui"))
	if used.ToolCalls != 3 {
		t.Fatalf("tool_calls = %d, want 3 (2 in t1, 1 in t2)", used.ToolCalls)
	}
	if used.Messages != 4 {
		t.Fatalf("messages = %d, want 4 (2 user, 2 assistant with text)", used.Messages)
	}
	if used.LastTurnMs != 8000 {
		t.Fatalf("last_turn_ms = %d, want 8000 (the two entries of t2 summed)", used.LastTurnMs)
	}
	if used.LastReply != "six dans le TUI, huit dans le web" {
		t.Fatalf("last_reply = %q, want the last non-empty assistant text", used.LastReply)
	}
}

func TestTheSummaryOfASubagentKeepsItsWireKeys(t *testing.T) {
	used := objectIn(t, subagentAtWork(t).listed(t)[0], "usage")
	for _, key := range []string{"tool_calls", "messages", "last_turn_ms", "last_reply"} {
		if _, present := used[key]; !present {
			t.Fatalf("usage lacks key %q: %v", key, used)
		}
	}
}

func TestTheBriefOfASubagentIsApartFromItsTask(t *testing.T) {
	row := subagentAtWork(t).row(t, "inventaire-tui")
	if row.Brief != "liste les messages" {
		t.Fatalf("brief = %q, want the departure instruction", row.Brief)
	}
	if row.Task != "regarde aussi le web" {
		t.Fatalf("task = %q, want the last user text", row.Task)
	}
}

func TestTheBriefOfASessionWithoutTranscriptIsOmitted(t *testing.T) {
	requireAbsent(t, newRig(t, state.Session{Name: "alpha"}).listed(t)[0], "brief")
}

func TestTheCapsAndThePauseAreStampedOnTheUsage(t *testing.T) {
	built := newRig(t, state.Session{
		Name: "game", CostCap: 5, TokenCap: 100000, CohortCostCap: 9, CohortTokenCap: 200000, PausedReason: pause.Cost,
	})
	built.said(t, "game", transcripts.Entry{Ts: firstReplyTs, Role: "assistant", Text: "done", Cost: 1.5})
	used := usageIn(t, built.row(t, "game"))
	if used.Cost != 1.5 || used.CostCap != 5 || used.TokenCap != 100000 || used.CohortCostCap != 9 || used.CohortTokenCap != 200000 {
		t.Fatalf("usage = %+v, want its cost kept and its four caps stamped", used)
	}
	if used.PausedReason != protocol.SessionPausedCost {
		t.Fatalf("paused reason = %q, want cost", used.PausedReason)
	}
}

func TestTheUsageIsFlaggedIncompleteWhenItsBudgetEndsMidRead(t *testing.T) {
	built := newRig(t, state.Session{Name: "lead"})
	writeReplies(t, built.journal("lead"), 1000)
	warm, _ := built.view().DetailedRow(t.Context(), "lead")
	if warm.Usage == nil || warm.UsageIncomplete || warm.LaunchedAt != firstReplyTs {
		t.Fatalf("row read in time = usage %v, incomplete %t, launched at %q, want complete since %q", warm.Usage, warm.UsageIncomplete, warm.LaunchedAt, firstReplyTs)
	}
	built.tallies.Forget(built.journal("lead"))
	cold, _ := built.view().DetailedRow(budgettest.After(2), "lead")
	if cold.Usage != nil || !cold.UsageIncomplete {
		t.Fatalf("row whose budget ended mid-read = usage %+v, incomplete %t, want no usage and incomplete", cold.Usage, cold.UsageIncomplete)
	}
	if cold.LaunchedAt != "" && cold.LaunchedAt != firstReplyTs {
		t.Fatalf("launched at %q, want empty or %q", cold.LaunchedAt, firstReplyTs)
	}
}

func writeReplies(t *testing.T, path string, count int) {
	t.Helper()
	var body strings.Builder
	for idx := range count {
		line, err := json.Marshal(transcripts.Entry{Ts: firstReplyTs, Role: "assistant", Text: fmt.Sprintf("réponse %d", idx), Cost: 0.01})
		if err != nil {
			t.Fatal(err)
		}
		body.Write(line)
		body.WriteByte('\n')
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body.String()), 0o600); err != nil {
		t.Fatal(err)
	}
}
