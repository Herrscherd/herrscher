package manager

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestClosingASubagentLetsTheParentListIt(t *testing.T) {
	h, _, _, _, _, st := newTestHandler(t, "")
	if err := st.SetHome(state.HomeRef{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSessionInSlot(state.Session{Owned: true, Name: "claude", ChannelID: "ch1", Type: "text"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSessionInSlot(state.Session{Owned: true, Name: "inventaire-tui", Parent: "claude", ChannelID: "ch9", Type: "text", Worktree: "/wt/x"}, nil); err != nil {
		t.Fatal(err)
	}
	p := state.TranscriptPath(h.PartDir(), "inventaire-tui")
	for _, e := range []state.TranscriptEntry{
		{Ts: "2026-07-26T14:03:00Z", Role: "user", Text: "liste les messages"},
		{Ts: "2026-07-26T14:03:04Z", Role: "assistant", Text: "fait", DurMs: 4000, Cost: 0.31},
	} {
		if err := state.AppendTranscript(quietLog(), p, e); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := h.sessionCloseRun(context.Background(), args("name", "inventaire-tui")); err != nil {
		t.Fatal(err)
	}
	row := parentListRow(t, h, "claude")
	if len(row.PreviousAgents) != 1 {
		t.Fatalf("previousAgents = %+v, want the closed sub-agent", row.PreviousAgents)
	}
	got := row.PreviousAgents[0]
	if got.Name != "inventaire-tui" || got.Status != "replied" || got.DurationMs != 4000 || got.Cost != 0.31 || got.EndedAt == "" {
		t.Fatalf("closed sub-agent = %+v", got)
	}
}

func TestClosedAgentsOfTheParentAreBoundedNewestFirst(t *testing.T) {
	h, _, _, _, _, st := newTestHandler(t, "")
	st.Sessions = []state.Session{{Name: "claude", Agent: "agent"}}
	for idx := range state.ClosedAgentsLimit + 3 {
		agent := state.ClosedAgent{Name: fmt.Sprintf("agent-%02d", idx), Status: state.AgentReplied}
		if err := st.RecordClosedAgent("claude", agent); err != nil {
			t.Fatal(err)
		}
	}
	row := parentListRow(t, h, "claude")
	if len(row.PreviousAgents) != state.ClosedAgentsLimit {
		t.Fatalf("kept %d closed agents, want %d", len(row.PreviousAgents), state.ClosedAgentsLimit)
	}
	if first := row.PreviousAgents[0].Name; first != "agent-22" {
		t.Fatalf("first = %q, want the newest agent-22", first)
	}
	if last := row.PreviousAgents[len(row.PreviousAgents)-1].Name; last != "agent-03" {
		t.Fatalf("last = %q, want agent-03, the oldest kept", last)
	}
}

func TestClosedAgentsOmittedWhenNoSubagentClosed(t *testing.T) {
	h, _, _, _, _, st := newTestHandler(t, "")
	st.Sessions = []state.Session{{Name: "claude", Agent: "agent"}}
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
	out, err := cli.Plain(h.sessionListRun(context.Background(), contracts.Input{JSON: true}))
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func parentListRow(t *testing.T, h *Handler, name string) sessionJSON {
	t.Helper()
	var rows []sessionJSON
	if err := json.Unmarshal([]byte(listJSON(t, h)), &rows); err != nil {
		t.Fatalf("not JSON: %v", err)
	}
	for _, row := range rows {
		if row.Name == name {
			return row
		}
	}
	t.Fatalf("no row for %q in %+v", name, rows)
	return sessionJSON{}
}
