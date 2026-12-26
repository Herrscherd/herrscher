package manager

import (
	"bytes"
	"context"
	"log/slog"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/session/home"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

func seedParentAndSubagent(t *testing.T, st *state.State, subagent string) {
	t.Helper()
	if err := st.SetHome(home.Ref{ID: "cat1", Type: "category"}); err != nil {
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

func closedAgentsOf(t *testing.T, st *state.State, parent string) []state.ClosedAgent {
	t.Helper()
	sess, found := st.FindSession(parent)
	if !found {
		t.Fatalf("no session %q", parent)
	}
	return sess.ClosedAgents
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
	closed := closedAgentsOf(t, st, "lead")
	if len(closed) != 1 {
		t.Fatalf("closed agents = %+v, want the closed sub-agent", closed)
	}
	got := closed[0]
	if got.Name != "inventaire-tui" || got.Status != "replied" || got.BusyMs != 4000 || got.Cost != 0.31 || got.EndedAt == "" {
		t.Fatalf("closed sub-agent = %+v", got)
	}
}

func TestClosingASubagentWithoutTranscriptRecordsItAsOpen(t *testing.T) {
	h, _, _, _, _, st := newTestHandler(t, "")
	seedParentAndSubagent(t, st, "inventaire-tui")
	if _, err := h.sessionCloseRun(context.Background(), args("name", "inventaire-tui")); err != nil {
		t.Fatal(err)
	}
	if closed := closedAgentsOf(t, st, "lead"); len(closed) != 1 || closed[0].Status != "open" {
		t.Fatalf("closed agents = %+v, want one open sub-agent", closed)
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
