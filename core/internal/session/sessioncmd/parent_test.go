package sessioncmd

import (
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/internal/session/home"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func familyStage(t *testing.T, recorded ...state.Session) (*stage, *state.State) {
	t.Helper()
	h, _, _, wt, _, st := newStage(t, "category")
	wt.path = t.TempDir()
	if err := st.SetHome(home.Ref{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}
	st.Sessions = recorded
	return h, st
}

func TestSessionCreateRefusesAParentThatWouldLoop(t *testing.T) {
	for _, parent := range []string{"fresh", "dangling", "below"} {
		h, st := familyStage(t, state.Session{Name: "dangling", Parent: "fresh"}, state.Session{Name: "below", Parent: "dangling"})
		_, err := h.needs().create(localCtx(), args("name", "fresh", "parent", parent))
		if invalid, ok := errors.AsType[*cli.InvalidValueError](err); !ok || invalid.Field != "parent" {
			t.Fatalf("parent %q: err = %v, want a cli.InvalidValueError on parent", parent, err)
		}
		if _, exists := st.FindSession("fresh"); exists {
			t.Fatalf("parent %q: a refused parent must not leave the session created", parent)
		}
	}
}

func TestSessionCreateAcceptsAParentOutsideItsOwnTree(t *testing.T) {
	for _, parent := range []string{"alpha", "beta", "unknown", ""} {
		h, st := familyStage(t, state.Session{Name: "alpha"}, state.Session{Name: "beta", Parent: "alpha"})
		if sess := createdSession(t, h, st, args("name", "gamma", "parent", parent)); sess.Parent != parent {
			t.Fatalf("parent = %q, want %q", sess.Parent, parent)
		}
	}
}
