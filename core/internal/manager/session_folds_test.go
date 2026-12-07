package manager

import (
	"context"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestSessionCloseForgetsTheTranscriptFold(t *testing.T) {
	h, _, _, _, _, st := newTestHandler(t, "")
	if err := st.SetHome(state.HomeRef{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSession(state.Session{Name: "demo", ChannelID: "ch9", Type: "text", Worktree: "/wt/x"}); err != nil {
		t.Fatal(err)
	}
	path := state.TranscriptPath(h.PartDir(), "demo")
	if err := state.AppendTranscript(path, state.TranscriptEntry{Ts: "t", Role: "user", Text: "salut"}); err != nil {
		t.Fatal(err)
	}
	h.Transcripts().Tally(path)
	if !h.Transcripts().Holds(path) {
		t.Fatal("the fold of the transcript must be held before the close")
	}

	if _, err := h.sessionCloseRun(context.Background(), args("name", "demo")); err != nil {
		t.Fatal(err)
	}
	if h.Transcripts().Holds(path) {
		t.Fatal("closing a session must forget the transcript fold it leaves behind")
	}
}

func TestSessionRenameForgetsTheOldTranscriptFold(t *testing.T) {
	h, _, sup, _, _, st := newTestHandler(t, "category")
	if err := st.SetHome(state.HomeRef{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.sessionCreateRun(context.Background(), args("name", "avant")); err != nil {
		t.Fatal(err)
	}
	old := state.TranscriptPath(h.PartDir(), "avant")
	seedTranscriptAndJournal(t, h, old)
	sup.started, sup.stopped = nil, nil
	h.Transcripts().Tally(old)
	if !h.Transcripts().Holds(old) {
		t.Fatal("the fold of the old transcript must be held before the rename")
	}

	if _, err := h.sessionRenameRun(context.Background(), args("name", "avant", "to", "apres")); err != nil {
		t.Fatal(err)
	}
	if h.Transcripts().Holds(old) {
		t.Fatal("renaming a session must forget the fold left at the old transcript path")
	}
}
