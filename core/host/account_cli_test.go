package host

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/conversation"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const absentBackendCommand = "herrscher-backend-absent-7f3a --model m"

func TestSetAccountRefusesWhenTheBackendCLIIsMissingAndWritesNothing(t *testing.T) {
	sess := carrySession("")
	sess.Cmd = absentBackendCommand
	f := newCarryFixture(t, sess, threeMessages()...)

	_, err := f.run(false)

	if !errors.Is(err, errBackendCLIMissing) {
		t.Fatalf("err = %v, want errBackendCLIMissing", err)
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

	if _, err := f.run(false); err != nil {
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
	released := false

	_, err := setSessionAccount(context.Background(), f.messages, clitext.NewMessages(), i18n.French, f.store, trackedClaim(&released), localEnds(f.messages), "alpha", "", false)
	if errors.Is(err, errBackendCLIMissing) {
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
	if err := requireBackendCLI(present); err != nil {
		t.Fatalf("err = %v, want the script found in the session directory", err)
	}
	absent := state.Session{Name: "alpha", Dir: t.TempDir(), Cmd: "./backend-7f3a --model m"}
	if err := requireBackendCLI(absent); !errors.Is(err, errBackendCLIMissing) {
		t.Fatalf("err = %v, want errBackendCLIMissing when the session directory lacks the script", err)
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

	if err := requireBackendCLI(sess); err != nil {
		t.Fatalf("a backend that lives in the session worktree must be found there: %v", err)
	}
}

func TestBackendCLIMissingFromTheWorktreeOfAWorktreeOnlySessionIsRefused(t *testing.T) {
	sess := state.Session{Name: "alpha", Vendor: backendfixture.Kind, Worktree: t.TempDir(), Cmd: "./bin/backend --model m"}

	if err := requireBackendCLI(sess); !errors.Is(err, errBackendCLIMissing) {
		t.Fatalf("err = %v, want errBackendCLIMissing", err)
	}
}
