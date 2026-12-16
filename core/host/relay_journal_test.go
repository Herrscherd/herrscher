package host

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/connlog"
	"github.com/Herrscherd/herrscher/core/keyproxy"
)

const callJournalConnection = "testbackend:arbor"

func TestCallJournalWarnsWhenRotationIsDeferred(t *testing.T) {
	dir, store := openCallJournal(t)
	type padded struct {
		Padding string `json:"padding"`
	}
	if _, err := store.Append(callJournalConnection, padded{Padding: strings.Repeat("x", 1<<20)}); err != nil {
		t.Fatal(err)
	}
	blockJournalRotation(t, dir)

	requireCallJournalWarning(t, recordCallJournalLog(t, store), "connection journal rotation deferred")
}

func TestCallJournalWarnsWhenWriteFails(t *testing.T) {
	dir, store := openCallJournal(t)
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}

	requireCallJournalWarning(t, recordCallJournalLog(t, store), "connection journal write failed")
}

func openCallJournal(t *testing.T) (string, *connlog.Store) {
	t.Helper()
	dir := t.TempDir()
	store, err := connlog.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	return dir, store
}

func recordCallJournalLog(t *testing.T, store *connlog.Store) string {
	t.Helper()
	var logs bytes.Buffer
	journal := callJournal{store: store, log: slog.New(slog.NewTextHandler(&logs, nil))}
	journal.Record(keyproxy.Call{Connection: callJournalConnection, Method: "GET", Path: "/probe", Level: contracts.LevelRead})
	return logs.String()
}

func requireCallJournalWarning(t *testing.T, out, warning string) {
	t.Helper()
	if !strings.Contains(out, warning) {
		t.Fatalf("log = %q, want the warning %q", out, warning)
	}
	if !strings.Contains(out, "connection="+callJournalConnection) {
		t.Fatalf("log = %q, want the warning to name connection %s", out, callJournalConnection)
	}
}

func blockJournalRotation(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("journal directory holds %d entries, want the single journal", len(entries))
	}
	if err = os.Mkdir(filepath.Join(dir, entries[0].Name()+".1"), 0o700); err != nil {
		t.Fatal(err)
	}
}
