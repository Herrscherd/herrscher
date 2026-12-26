package manager

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/protocol"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

func seedParentAndSubagent(t *testing.T, st *state.State, subagent string) {
	t.Helper()
	if err := st.SetHome(state.HomeRef{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSessionInSlot(state.Session{Owned: true, Name: "lead", ChannelID: "ch1", Type: "text"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSessionInSlot(state.Session{Owned: true, Name: subagent, Parent: "lead", ChannelID: "ch9", Type: "text", Worktree: "/wt/x"}, nil); err != nil {
		t.Fatal(err)
	}
}

func appendTurns(t *testing.T, h *Handler, name string, entries ...transcripts.Entry) {
	t.Helper()
	p := transcripts.Path(h.partDir, name)
	for i := range entries {
		if err := transcripts.Append(quietLog(), p, entries[i]); err != nil {
			t.Fatal(err)
		}
	}
}

func TestClosingASubagentLetsTheParentListIt(t *testing.T) {
	h, _, _, _, _, st := newTestHandler(t, "")
	seedParentAndSubagent(t, st, "inventaire-tui")
	appendTurns(
		t, h, "inventaire-tui",
		transcripts.Entry{Ts: "2026-07-26T14:03:00Z", Role: "user", Text: "liste les messages", Cost: 0.05},
		transcripts.Entry{Ts: "2026-07-26T14:03:04Z", Role: "assistant", Text: "fait", DurMs: 4000, Cost: 0.31},
	)
	if _, err := h.sessionCloseRun(context.Background(), args("name", "inventaire-tui")); err != nil {
		t.Fatal(err)
	}
	row := parentListRow(t, h, "lead")
	if len(row.PreviousAgents) != 1 {
		t.Fatalf("previousAgents = %+v, want the closed sub-agent", row.PreviousAgents)
	}
	got := row.PreviousAgents[0]
	if got.Name != "inventaire-tui" || got.Status != "replied" || got.DurationMs != 4000 || got.Cost != 0.31 || got.EndedAt == "" {
		t.Fatalf("closed sub-agent = %+v", got)
	}
}

func TestClosingASubagentWithoutTranscriptRecordsItAsOpen(t *testing.T) {
	h, _, _, _, _, st := newTestHandler(t, "")
	seedParentAndSubagent(t, st, "inventaire-tui")
	if _, err := h.sessionCloseRun(context.Background(), args("name", "inventaire-tui")); err != nil {
		t.Fatal(err)
	}
	row := parentListRow(t, h, "lead")
	if len(row.PreviousAgents) != 1 || row.PreviousAgents[0].Status != "open" {
		t.Fatalf("previousAgents = %+v, want one open sub-agent", row.PreviousAgents)
	}
}

func TestClosingASubagentWhoseParentIsGoneRecordsNothingAndWarnsNothing(t *testing.T) {
	h, _, _, _, _, st := newTestHandler(t, "")
	seedParentAndSubagent(t, st, "inventaire-tui")
	if _, err := st.RemoveSession("lead"); err != nil {
		t.Fatal(err)
	}
	var warnings bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&warnings, &slog.HandlerOptions{Level: slog.LevelWarn})))
	t.Cleanup(func() { slog.SetDefault(previous) })
	if _, err := h.sessionCloseRun(context.Background(), args("name", "inventaire-tui")); err != nil {
		t.Fatal(err)
	}
	if _, present := st.FindSession("inventaire-tui"); present {
		t.Fatal("the sub-agent stayed after its close")
	}
	if warnings.Len() > 0 {
		t.Fatalf("a missing parent logged at WARN or above: %s", warnings.String())
	}
}

func TestClosedAgentsOfTheParentAreBoundedNewestFirstOnRead(t *testing.T) {
	h, _, _, _, _, st := newTestHandler(t, "")
	var kept []state.ClosedAgent
	for idx := range state.ClosedAgentsLimit + 5 {
		kept = append(kept, state.ClosedAgent{Name: fmt.Sprintf("agent-%02d", idx), Status: transcripts.OutcomeReplied})
	}
	st.Sessions = []state.Session{{Name: "lead", Agent: "agent", ClosedAgents: kept}}
	row := parentListRow(t, h, "lead")
	if len(row.PreviousAgents) != state.ClosedAgentsLimit {
		t.Fatalf("listed %d closed agents, want %d", len(row.PreviousAgents), state.ClosedAgentsLimit)
	}
	last := fmt.Sprintf("agent-%02d", state.ClosedAgentsLimit+4)
	if first := row.PreviousAgents[0].Name; first != last {
		t.Fatalf("first = %q, want the newest %q", first, last)
	}
	oldest := fmt.Sprintf("agent-%02d", 5)
	if tail := row.PreviousAgents[len(row.PreviousAgents)-1].Name; tail != oldest {
		t.Fatalf("last = %q, want the oldest kept %q", tail, oldest)
	}
}

func TestClosedAgentsOmittedWhenNoSubagentClosed(t *testing.T) {
	h, _, _, _, _, st := newTestHandler(t, "")
	st.Sessions = []state.Session{{Name: "lead", Agent: "agent"}}
	out := listJSON(t, h)
	var rows []map[string]any
	if err := json.Unmarshal([]byte(out), &rows); err != nil {
		t.Fatalf("not JSON: %v (%q)", err, out)
	}
	if _, present := rows[0]["previousAgents"]; present {
		t.Fatalf("previousAgents present without a closed sub-agent: %v", rows[0])
	}
}

func listJSON(t *testing.T, h *Handler) string {
	t.Helper()
	out, err := plainJSON(h.sessionListRun(context.Background(), contracts.Input{JSON: true}))
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func parentListRow(t *testing.T, h *Handler, name string) protocol.SessionRow {
	t.Helper()
	var rows []protocol.SessionRow
	if err := json.Unmarshal([]byte(listJSON(t, h)), &rows); err != nil {
		t.Fatalf("not JSON: %v", err)
	}
	for i := range rows {
		if rows[i].Name == name {
			return rows[i]
		}
	}
	t.Fatalf("no row for %q in %+v", name, rows)
	return protocol.SessionRow{}
}
