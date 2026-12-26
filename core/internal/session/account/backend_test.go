package account_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/internal/conversation"
	"github.com/Herrscherd/herrscher/core/internal/session/account"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionstore"
)

const absentBackendCommand = "herrscher-backend-absent-7f3a --model m"

func TestSetAccountRefusesWhenTheBackendCLIIsMissingAndWritesNothing(t *testing.T) {
	sess := carrySession("")
	sess.Cmd = absentBackendCommand
	f := newCarryFixture(t, sess, threeMessages()...)

	err := f.run(false)

	if !errors.Is(err, account.ErrBackendMissing) {
		t.Fatalf("err = %v, want account.ErrBackendMissing", err)
	}
	if got := f.session(); got.Account != "perso" || got.ResumeToken != "tok" {
		t.Fatalf("session = account %q token %q; a refused change must keep perso tok", got.Account, got.ResumeToken)
	}
	requireNoTranscriptIn(t, f.to)
}

func TestSetAccountAcceptsABackendCommandOnThePath(t *testing.T) {
	sess := carrySession("")
	sess.Cmd = "sh --model m"
	f := newCarryFixture(t, sess, threeMessages()...)

	if err := f.run(false); err != nil {
		t.Fatalf("err = %v, want the change to go through", err)
	}
	if got := f.session(); got.Account != "pro" {
		t.Fatalf("account = %q, want pro", got.Account)
	}
}

func requireNoTranscriptIn(t *testing.T, store conversation.Store) {
	t.Helper()
	path, err := store.TranscriptPath(carryDir, "probe")
	if err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("%d transcript(s) written in %s; a refused change must write none", len(entries), filepath.Dir(path))
	}
}

func TestSetAccountOnARemoteSessionIgnoresTheLocalBackendCLI(t *testing.T) {
	sess := state.Session{Name: "alpha", Vendor: backendfixture.Kind, Dir: carryDir, Host: "remote-box", Cmd: absentBackendCommand}
	f := newCarryFixture(t, sess)

	err := account.New(f.needs(idleClaim(false), f.localEnd)).Set(t.Context(), account.Change{Session: "alpha"})
	if errors.Is(err, account.ErrBackendMissing) {
		t.Fatal("a remote session runs its backend on the other machine: the local absence of the command must not refuse the change")
	}
	if err != nil {
		t.Fatalf("err = %v, want the change to go through", err)
	}
}

func TestRequireBackendCLIResolvesARelativeCommandFromTheSessionDirectory(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "backend-7f3a"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	present := state.Session{Name: "alpha", Dir: dir, Cmd: "./backend-7f3a --model m"}
	if err := account.RequireBackend(recorded(t, present)); err != nil {
		t.Fatalf("err = %v, want the script found in the session directory", err)
	}
	absent := state.Session{Name: "alpha", Dir: t.TempDir(), Cmd: "./backend-7f3a --model m"}
	if err := account.RequireBackend(recorded(t, absent)); !errors.Is(err, account.ErrBackendMissing) {
		t.Fatalf("err = %v, want account.ErrBackendMissing when the session directory lacks the script", err)
	}
}

func TestBackendCLIIsFoundInTheWorktreeOfAWorktreeOnlySession(t *testing.T) {
	worktree := t.TempDir()
	if err := os.MkdirAll(filepath.Join(worktree, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(worktree, "bin", "backend"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	sess := state.Session{Name: "alpha", Vendor: backendfixture.Kind, Worktree: worktree, Cmd: "./bin/backend --model m"}

	if err := account.RequireBackend(recorded(t, sess)); err != nil {
		t.Fatalf("a backend that lives in the session worktree must be found there: %v", err)
	}
}

func TestBackendCLIMissingFromTheWorktreeOfAWorktreeOnlySessionIsRefused(t *testing.T) {
	sess := state.Session{Name: "alpha", Vendor: backendfixture.Kind, Worktree: t.TempDir(), Cmd: "./bin/backend --model m"}

	if err := account.RequireBackend(recorded(t, sess)); !errors.Is(err, account.ErrBackendMissing) {
		t.Fatalf("err = %v, want account.ErrBackendMissing", err)
	}
}

func recorded(t *testing.T, sess state.Session) account.Session {
	t.Helper()
	store := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	store.Sessions = append(store.Sessions, sess)
	session, found := sessionstore.Accounts{Store: store}.Find(sess.Name)
	if !found {
		t.Fatalf("session %q is not recorded", sess.Name)
	}
	return session
}
