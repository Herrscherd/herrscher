package host

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/conversation"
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
