package manager

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

func archivedTranscripts(t *testing.T, h *Handler, prefix string) []string {
	t.Helper()
	entries, err := os.ReadDir(transcripts.Dir(h.partDir))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), prefix) {
			names = append(names, filepath.Join(transcripts.Dir(h.partDir), entry.Name()))
		}
	}
	return names
}

func TestClosingASubagentMovesItsTranscriptAside(t *testing.T) {
	h, _, _, _, _, st := newTestHandler(t, "")
	seedParentAndSubagent(t, st, "archive-tui")
	appendTurns(t, h, "archive-tui", transcripts.Entry{Ts: "2026-07-26T14:03:00Z", Role: "user", Text: "ancien tour"})
	if _, err := h.sessionCloseRun(context.Background(), args("name", "archive-tui")); err != nil {
		t.Fatal(err)
	}
	if live := transcripts.Read(quietLog(), transcripts.Path(h.partDir, "archive-tui"), 0); len(live) != 0 {
		t.Fatalf("live transcript still holds %+v after close", live)
	}
	archives := archivedTranscripts(t, h, "archive-tui.closed-")
	if len(archives) != 1 {
		t.Fatalf("archives = %v, want exactly one", archives)
	}
	kept := transcripts.Read(quietLog(), archives[0], 0)
	if len(kept) != 1 || kept[0].Text != "ancien tour" {
		t.Fatalf("archive = %+v, want the closed sub-agent's turn", kept)
	}
}

func TestAReusedSubagentNameStartsWithAnEmptyTranscript(t *testing.T) {
	h, _, _, _, _, st := newTestHandler(t, "")
	seedParentAndSubagent(t, st, "archive-tui")
	appendTurns(t, h, "archive-tui", transcripts.Entry{Ts: "2026-07-26T14:03:00Z", Role: "user", Text: "ancien tour"})
	if _, err := h.sessionCloseRun(context.Background(), args("name", "archive-tui")); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSessionInSlot(state.Session{Owned: true, Name: "archive-tui", Parent: "lead", ChannelID: "ch10", Type: "text", Worktree: "/wt/y"}, nil); err != nil {
		t.Fatal(err)
	}
	if reused := transcripts.Read(quietLog(), transcripts.Path(h.partDir, "archive-tui"), 0); len(reused) != 0 {
		t.Fatalf("new session inherited %+v from the closed one", reused)
	}
}

func TestClosingPastTheParentLimitDeletesTheArchiveOfTheDroppedAgent(t *testing.T) {
	h, _, _, _, _, st := newTestHandler(t, "")
	seedParentAndSubagent(t, st, "agent-00")
	for idx := range state.ClosedAgentsLimit + 1 {
		name := fmt.Sprintf("agent-%02d", idx)
		if idx > 0 {
			if err := st.AddSessionInSlot(state.Session{Owned: true, Name: name, Parent: "lead", ChannelID: fmt.Sprintf("ch%02d", idx+10), Type: "text", Worktree: fmt.Sprintf("/wt/%02d", idx)}, nil); err != nil {
				t.Fatal(err)
			}
		}
		appendTurns(t, h, name, transcripts.Entry{Ts: "2026-07-26T14:03:00Z", Role: "user", Text: "tour"})
		if _, err := h.sessionCloseRun(context.Background(), args("name", name)); err != nil {
			t.Fatal(err)
		}
	}
	if dropped := archivedTranscripts(t, h, "agent-00.closed-"); len(dropped) != 0 {
		t.Fatalf("archives of the dropped agent = %v, want none", dropped)
	}
	if kept := archivedTranscripts(t, h, "agent-01.closed-"); len(kept) != 1 {
		t.Fatalf("archives of a kept agent = %v, want one", kept)
	}
}

func TestClosingAParentDeletesTheArchivesOfItsSubagents(t *testing.T) {
	h, _, _, _, _, st := newTestHandler(t, "")
	seedParentAndSubagent(t, st, "inventaire")
	appendTurns(t, h, "inventaire", transcripts.Entry{Ts: "2026-07-26T14:03:00Z", Role: "user", Text: "tour"})
	if _, err := h.sessionCloseRun(context.Background(), args("name", "inventaire")); err != nil {
		t.Fatal(err)
	}
	if archives := archivedTranscripts(t, h, "inventaire.closed-"); len(archives) != 1 {
		t.Fatalf("archives before the parent's close = %v, want one", archives)
	}
	if _, err := h.sessionCloseRun(context.Background(), args("name", "lead")); err != nil {
		t.Fatal(err)
	}
	if archives := archivedTranscripts(t, h, "inventaire.closed-"); len(archives) != 0 {
		t.Fatalf("archives after the parent's close = %v, want none", archives)
	}
}

func TestClosingASubagentOfAGoneParentDeletesItsArchive(t *testing.T) {
	h, _, _, _, _, st := newTestHandler(t, "")
	seedParentAndSubagent(t, st, "inventaire-tui")
	appendTurns(t, h, "inventaire-tui", transcripts.Entry{Ts: "2026-07-26T14:03:00Z", Role: "user", Text: "tour"})
	if _, err := st.RemoveSession("lead"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.sessionCloseRun(context.Background(), args("name", "inventaire-tui")); err != nil {
		t.Fatal(err)
	}
	if archives := archivedTranscripts(t, h, "inventaire-tui.closed-"); len(archives) != 0 {
		t.Fatalf("archives = %v, want none for a sub-agent nobody can list", archives)
	}
}

func TestAFailedSaveOfTheParentKeepsTheArchivesOfItsSubagents(t *testing.T) {
	h, _, _, _, _, st := newTestHandler(t, "")
	seedParentAndSubagent(t, st, "inventaire")
	appendTurns(t, h, "inventaire", transcripts.Entry{Ts: "2026-07-26T14:03:00Z", Role: "user", Text: "tour"})
	if _, err := h.sessionCloseRun(context.Background(), args("name", "inventaire")); err != nil {
		t.Fatal(err)
	}
	makeStateDirUnwritable(t, st.Path())
	if _, err := h.sessionCloseRun(context.Background(), args("name", "lead")); err == nil {
		t.Fatal("closing the parent succeeded although its removal could not be saved")
	}
	if archives := archivedTranscripts(t, h, "inventaire.closed-"); len(archives) != 1 {
		t.Fatalf("archives = %v, want the sub-agent's archive kept", archives)
	}
}
