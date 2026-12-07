package manager

import (
	"context"
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/gitref"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestSessionCreateRecordsBase(t *testing.T) {
	h, _, _, _, _, st := newTestHandler(t, "")
	if err := st.SetHome(state.HomeRef{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.sessionCreateRun(context.Background(), args("name", "beta", "base", "session/alpha")); err != nil {
		t.Fatalf("create: %v", err)
	}
	sess, ok := st.FindSession("beta")
	if !ok || sess.Base != "session/alpha" {
		t.Fatalf("base not recorded on session: %+v", sess)
	}
}

func TestSessionCreateLeavesBaseUnrecordedWhenAbsent(t *testing.T) {
	h, _, _, _, _, st := newTestHandler(t, "")
	if err := st.SetHome(state.HomeRef{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.sessionCreateRun(context.Background(), args("name", "beta")); err != nil {
		t.Fatalf("create: %v", err)
	}
	sess, ok := st.FindSession("beta")
	if !ok || sess.Base != "" {
		t.Fatalf("expected no recorded base: %+v", sess)
	}
}

func TestSessionCreateRefusesBaseLikeFlagBeforeAnyWork(t *testing.T) {
	h, d, _, wt, _, st := newTestHandler(t, "")
	if err := st.SetHome(state.HomeRef{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}
	_, err := h.sessionCreateRun(context.Background(), args("name", "gamma", "base", "--output=x"))
	if !errors.Is(err, gitref.ErrLooksLikeFlag) {
		t.Fatalf("err = %v, want ErrLooksLikeFlag", err)
	}
	if len(wt.created) != 0 || len(d.created) != 0 {
		t.Fatalf("refused base still did work: worktrees %+v channels %+v", wt.created, d.created)
	}
	if _, ok := st.FindSession("gamma"); ok {
		t.Fatal("refused base still persisted a session")
	}
}
