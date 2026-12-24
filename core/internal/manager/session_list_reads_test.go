package manager

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type countingBranchWT struct {
	*fakeWT

	reads *int
}

func (w countingBranchWT) BranchAt(context.Context, string) (string, error) {
	*w.reads++
	return "feature/x", nil
}

func addListedSession(t *testing.T, st *state.State) {
	t.Helper()
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "alpha", Worktree: filepath.Join(t.TempDir(), "alpha")}, nil); err != nil {
		t.Fatal(err)
	}
}

func TestSessionListTextNeverReadsTheBranch(t *testing.T) {
	h, _, _, wt, _, st := newTestHandler(t, "category")
	reads := 0
	h.wt = countingBranchWT{fakeWT: wt, reads: &reads}
	addListedSession(t, st)
	res, err := h.sessionListRun(context.Background(), contracts.Input{})
	if err != nil {
		t.Fatal(err)
	}
	mustText(t, res)
	if reads != 0 {
		t.Fatalf("session list en texte a lu la branche %d fois, want 0", reads)
	}
}

func TestSessionListJSONReadsTheBranch(t *testing.T) {
	h, _, _, wt, _, st := newTestHandler(t, "category")
	reads := 0
	h.wt = countingBranchWT{fakeWT: wt, reads: &reads}
	addListedSession(t, st)
	res, err := h.sessionListRun(context.Background(), contracts.Input{JSON: true})
	if err != nil {
		t.Fatal(err)
	}
	out := mustJSON(t, res)
	if reads == 0 {
		t.Fatal("session list en JSON n'a pas lu la branche")
	}
	if !strings.Contains(out, `"branch":"feature/x"`) {
		t.Fatalf("session list JSON = %s, want la branche lue", out)
	}
}
