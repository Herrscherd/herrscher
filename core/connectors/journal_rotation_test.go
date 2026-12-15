package connectors

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/internal/jsonl"
)

func TestADeferredJournalRotationKeepsTheEntryAndWarns(t *testing.T) {
	journal := Open(t.TempDir(), testFamily).Journal()
	path := journal.operatorPath()
	appendPadded(t, journal, journalRotateBytes*3/4)
	blockJournalRotation(t, path)
	logs := captureDefaultLog(t)

	appendPadded(t, journal, journalRotateBytes/2)

	if !strings.Contains(logs.String(), "connector journal rotation deferred") {
		t.Fatalf("log = %q, want the deferred rotation warned", logs.String())
	}
	current, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if lines := bytes.Count(current, []byte("\n")); lines != 2 {
		t.Fatalf("current file holds %d entries, want both kept in it", lines)
	}
}

func appendPadded(t *testing.T, journal Journal, size int) {
	t.Helper()
	entry := Entry{Time: time.Now(), Instance: "gdrive", Op: opRead, Outcome: OutcomeDone, Reason: strings.Repeat("x", size)}
	if err := journal.Append(t.Context(), entry); err != nil {
		t.Fatal(err)
	}
}

func blockJournalRotation(t *testing.T, path string) {
	t.Helper()
	if err := os.WriteFile(jsonl.Generation(path, JournalGenerations-1), []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(jsonl.Generation(path, JournalGenerations), "held"), 0o700); err != nil {
		t.Fatal(err)
	}
}

func captureDefaultLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	return &logs
}
