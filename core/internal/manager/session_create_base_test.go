package manager

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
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

func TestSessionCreateRecordsHeadBaseWhenNoBaseGiven(t *testing.T) {
	h, _, _, wt, _, st := newTestHandler(t, "")
	wt.headBase = "develop"
	if err := st.SetHome(state.HomeRef{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.sessionCreateRun(context.Background(), args("name", "beta")); err != nil {
		t.Fatalf("create: %v", err)
	}
	sess, ok := st.FindSession("beta")
	if !ok || sess.Base != "develop" {
		t.Fatalf("head branch not recorded as base: %+v", sess)
	}
}

func TestSessionCreateDoesNotRecordUnappliedBaseAndSaysSo(t *testing.T) {
	h, _, _, wt, _, st := newTestHandler(t, "")
	wt.unapplied = true
	if err := st.SetHome(state.HomeRef{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}
	res, err := h.sessionCreateRun(context.Background(), args("name", "beta", "base", "session/alpha"))
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	sess, ok := st.FindSession("beta")
	if !ok || sess.Base != "" {
		t.Fatalf("unapplied base recorded: %+v", sess)
	}
	if !strings.Contains(fmt.Sprint(res.Data()), `"session/alpha"`) {
		t.Fatalf("reply does not name the base that was not applied: %v", res.Data())
	}
}

func TestSessionCreateRecordsNoBaseOutsideGitRepo(t *testing.T) {
	h, _, _, wt, _, st := newTestHandler(t, "")
	wt.notGit = true
	if err := st.SetHome(state.HomeRef{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.sessionCreateRun(context.Background(), args("name", "beta", "base", "session/alpha")); err != nil {
		t.Fatalf("create: %v", err)
	}
	sess, ok := st.FindSession("beta")
	if !ok || sess.Base != "" {
		t.Fatalf("base recorded for a session with no worktree: %+v", sess)
	}
}

func TestSessionCreateSharedSessionNamesTheSharedNotice(t *testing.T) {
	h, _, _, _, _, st := newTestHandler(t, "")
	if err := st.SetHome(state.HomeRef{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}
	res, err := h.sessionCreateRun(context.Background(), args("name", "beta", "shared", "true", "base", "session/alpha"))
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	sess, ok := st.FindSession("beta")
	if !ok || sess.Base != "" {
		t.Fatalf("shared session recorded a base: %+v", sess)
	}
	notice := h.textIn(h.noticeLanguage(""), clitext.SessionCreateBaseIgnoredShared, clitext.Params{clitext.ParamRef: strconv.Quote("session/alpha")})
	if !strings.Contains(fmt.Sprint(res.Data()), notice) {
		t.Fatalf("reply does not carry the shared-session notice %q: %v", notice, res.Data())
	}
}

func TestBaseIgnoredKeyFollowsSharedSession(t *testing.T) {
	if got := baseIgnoredKey(true); got != clitext.SessionCreateBaseIgnoredShared {
		t.Fatalf("shared key = %q, want %q", got, clitext.SessionCreateBaseIgnoredShared)
	}
	if got := baseIgnoredKey(false); got != clitext.SessionCreateBaseIgnored {
		t.Fatalf("worktree key = %q, want %q", got, clitext.SessionCreateBaseIgnored)
	}
}
