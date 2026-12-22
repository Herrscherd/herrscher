package manager

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/state"
)

func archivedTranscripts(t *testing.T, h *Handler, prefix string) []string {
	t.Helper()
	entries, err := os.ReadDir(state.TranscriptsDir(h.partDir))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), prefix) {
			names = append(names, filepath.Join(state.TranscriptsDir(h.partDir), entry.Name()))
		}
	}
	return names
}

func TestClosingASubagentMovesItsTranscriptAside(t *testing.T) {
	h, _, _, _, _, st := newTestHandler(t, "")
	seedParentAndSubagent(t, st, "archive-tui")
	appendTurns(t, h, "archive-tui", state.TranscriptEntry{Ts: "2026-07-26T14:03:00Z", Role: "user", Text: "ancien tour"})
	if _, err := h.sessionCloseRun(context.Background(), args("name", "archive-tui")); err != nil {
		t.Fatal(err)
	}
	if live := state.ReadTranscript(quietLog(), state.TranscriptPath(h.partDir, "archive-tui"), 0); len(live) != 0 {
		t.Fatalf("live transcript still holds %+v after close", live)
	}
	archives := archivedTranscripts(t, h, "archive-tui.closed-")
	if len(archives) != 1 {
		t.Fatalf("archives = %v, want exactly one", archives)
	}
	kept := state.ReadTranscript(quietLog(), archives[0], 0)
	if len(kept) != 1 || kept[0].Text != "ancien tour" {
		t.Fatalf("archive = %+v, want the closed sub-agent's turn", kept)
	}
}

func TestAReusedSubagentNameStartsWithAnEmptyTranscript(t *testing.T) {
	h, _, _, _, _, st := newTestHandler(t, "")
	seedParentAndSubagent(t, st, "archive-tui")
	appendTurns(t, h, "archive-tui", state.TranscriptEntry{Ts: "2026-07-26T14:03:00Z", Role: "user", Text: "ancien tour"})
	if _, err := h.sessionCloseRun(context.Background(), args("name", "archive-tui")); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSessionInSlot(state.Session{Owned: true, Name: "archive-tui", Parent: "lead", ChannelID: "ch10", Type: "text", Worktree: "/wt/y"}, nil); err != nil {
		t.Fatal(err)
	}
	if reused := state.ReadTranscript(quietLog(), state.TranscriptPath(h.partDir, "archive-tui"), 0); len(reused) != 0 {
		t.Fatalf("new session inherited %+v from the closed one", reused)
	}
}
