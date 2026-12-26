package manager

import (
	"context"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/session/home"
)

func TestSessionCreateTerminalOnlyIgnoresWorkspaceProject(t *testing.T) {
	h, d, _, _, _, st := newTestHandler(t, "terminal")
	if err := st.SetHome(home.Ref{ID: "terminal", Type: "terminal"}); err != nil {
		t.Fatal(err)
	}
	h.homes = homesOf(home.Needs{Home: d, Terminal: &fakeChannelAdmin{channelKind: "terminal", idPrefix: "terminal/"}})
	if err := st.SetWorkspace("/workspaces/demo"); err != nil {
		t.Fatal(err)
	}

	if _, err := h.sessionCreateRun(localCtx(),
		args("name", "main", "terminal-only", "true", "shared", "true")); err != nil {
		t.Fatalf("terminal-only create with workspace root should succeed, got: %v", err)
	}

	if _, ok := st.FindSession("main"); !ok {
		t.Fatal("terminal-only session was not created")
	}
}

func TestSessionCreateNoProjectRootsAtWorkspace(t *testing.T) {
	h, _, _, _, _, st := newTestHandler(t, "category")
	if err := st.SetHome(home.Ref{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetWorkspace("/workspaces/demo"); err != nil {
		t.Fatal(err)
	}

	if _, err := h.sessionCreateRun(localCtx(),
		args("name", "demo", "shared", "true")); err != nil {
		t.Fatalf("no-project create with workspace root should succeed, got: %v", err)
	}
	sess, ok := st.FindSession("demo")
	if !ok {
		t.Fatal("session was not created")
	}
	if sess.Dir != "/workspaces/demo" {
		t.Fatalf("Dir = %q, want workspace root", sess.Dir)
	}
}

func TestSessionCreateNoWorkspaceInheritsPwd(t *testing.T) {
	h, _, _, _, _, st := newTestHandler(t, "category")
	if err := st.SetHome(home.Ref{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}

	if _, err := h.sessionCreateRun(localCtx(),
		args("name", "demo", "shared", "true")); err != nil {
		t.Fatalf("no-workspace create should succeed, got: %v", err)
	}
	sess, ok := st.FindSession("demo")
	if !ok {
		t.Fatal("session was not created")
	}
	if sess.Dir != "" {
		t.Fatalf("Dir = %q, want empty (pwd fallback)", sess.Dir)
	}
}

func TestSessionCreateTerminalOnlyRoutesToTerminalAdmin(t *testing.T) {
	h, chat, _, _, _, st := newTestHandler(t, "category")
	if err := st.SetHome(home.Ref{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}
	term := &fakeChannelAdmin{channelKind: "terminal", idPrefix: "terminal/"}
	h.homes = homesOf(home.Needs{Home: chat, Terminal: term})

	if _, err := h.sessionCreateRun(localCtx(),
		args("name", "main", "terminal-only", "true", "shared", "true")); err != nil {
		t.Fatalf("terminal-only create should succeed, got: %v", err)
	}
	if len(term.created) != 1 || term.created[0] != "inst__main" {
		t.Fatalf("terminal admin should mint the channel, got %+v", term.created)
	}
	if len(chat.created) != 0 {
		t.Fatalf("chat admin must not mint a terminal-only channel, got %+v", chat.created)
	}

	if _, err := h.sessionCloseRun(context.Background(), args("name", "main")); err != nil {
		t.Fatalf("close should succeed, got: %v", err)
	}
	if len(term.archived) != 1 {
		t.Fatalf("terminal admin should archive the channel, got %+v", term.archived)
	}
	if len(chat.archived) != 0 {
		t.Fatalf("chat admin must not archive a terminal-only channel, got %+v", chat.archived)
	}
}
