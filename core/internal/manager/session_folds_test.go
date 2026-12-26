package manager

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/home"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

const (
	foldEarlierCost   = `{"ts":"2026-08-04T00:00:00Z","role":"assistant","text":"done","cost":1}` + "\n"
	foldRewrittenCost = `{"ts":"2026-08-04T00:00:00Z","role":"assistant","text":"done","cost":6}` + "\n"
	foldClosingTurn   = `{"ts":"2026-08-04T00:00:01Z","role":"user","text":"a closing turn long enough to fill the whole anchor window of the fold"}` + "\n"
)

func writeFoldTranscript(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func linkFoldAlias(t *testing.T, path string) string {
	t.Helper()
	alias := filepath.Join(filepath.Dir(path), ".fold-alias")
	if err := os.Link(path, alias); err != nil {
		t.Fatal(err)
	}
	return alias
}

func TestSessionCloseForgetsTheTranscriptFold(t *testing.T) {
	h, _, _, _, _, st := newTestHandler(t, "")
	if err := st.SetHome(home.Ref{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "demo", ChannelID: "ch9", Type: "text", Worktree: "/wt/x"}, nil); err != nil {
		t.Fatal(err)
	}
	path := transcripts.Path(h.PartDir(), "demo")
	writeFoldTranscript(t, path, foldEarlierCost+foldClosingTurn)
	if got := h.folds.Tally(path).Cost; got != 1 {
		t.Fatalf("first fold cost = %v, want 1", got)
	}
	alias := linkFoldAlias(t, path)

	if _, err := h.sessionCloseRun(context.Background(), args("name", "demo")); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(alias, path); err != nil {
		t.Fatal(err)
	}
	writeFoldTranscript(t, alias, foldRewrittenCost+foldClosingTurn)
	if got := h.folds.Tally(path).Cost; got != 6 {
		t.Fatalf("after a close and a same-inode rewrite, Tally cost = %v, want 6 (a stale fold was served)", got)
	}
}

func TestSessionRenameForgetsTheOldTranscriptFold(t *testing.T) {
	h, _, sup, _, _, st := newTestHandler(t, "category")
	if err := st.SetHome(home.Ref{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.sessionCreateRun(localCtx(), args("name", "avant")); err != nil {
		t.Fatal(err)
	}
	old := transcripts.Path(h.PartDir(), "avant")
	seedTranscriptAndJournal(t, h, old)
	writeFoldTranscript(t, old, foldEarlierCost+foldClosingTurn)
	sup.started, sup.stopped = nil, nil
	if got := h.folds.Tally(old).Cost; got != 1 {
		t.Fatalf("first fold cost = %v, want 1", got)
	}
	alias := linkFoldAlias(t, old)

	if _, err := h.sessionRenameRun(context.Background(), args("name", "avant", "to", "apres")); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(alias, old); err != nil {
		t.Fatal(err)
	}
	writeFoldTranscript(t, alias, foldRewrittenCost+foldClosingTurn)
	if got := h.folds.Tally(old).Cost; got != 6 {
		t.Fatalf("after a rename and a same-inode rewrite at the old path, Tally cost = %v, want 6 (a stale fold was served)", got)
	}
}
