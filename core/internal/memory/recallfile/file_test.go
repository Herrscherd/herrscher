package recallfile_test

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/memory"
	"github.com/Herrscherd/herrscher/core/internal/memory/recallfile"
)

func ledgerIn(t *testing.T) recallfile.File {
	t.Helper()
	return recallfile.Beside(filepath.Join(t.TempDir(), "state.json"))
}

func TestTheFileGivesBackWhatWasChanged(t *testing.T) {
	ledger := ledgerIn(t)
	last := time.Date(2026, 12, 22, 9, 30, 0, 500, time.FixedZone("", 3600))
	err := ledger.Change(t.Context(), func(counts *memory.Counts) {
		counts.Counted = true
		counts.Memories = map[string]memory.Tally{"agents/a": {Recalls: 2, Last: last}}
		counts.Forget("agents/b", last)
		counts.Turns = []memory.CountedTurn{{ID: "inc/t1", At: last}}
	})
	if err != nil {
		t.Fatalf("Change: %v", err)
	}
	kept, err := ledger.Read()
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	tally, known := kept.Of("agents/a")
	if !known || tally.Recalls != 2 || tally.Last.Format(time.RFC3339Nano) != "2026-12-22T08:30:00Z" {
		t.Fatalf("tally = %+v, known = %t, want 2 recalls and the last one to the second in UTC", tally, known)
	}
	if !kept.Forgotten["agents/b"].Equal(last) || len(kept.Turns) != 1 || kept.Turns[0].ID != "inc/t1" || !kept.Turns[0].At.Equal(last.Truncate(time.Second)) {
		t.Fatalf("kept = %+v, want the forgotten memory and the turn with its date", kept)
	}
}

func TestAnUnreadableFileIsLeftAsItIs(t *testing.T) {
	ledger := ledgerIn(t)
	garbage := []byte("{not json")
	if err := os.WriteFile(ledger.Path(), garbage, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ledger.Read(); err == nil {
		t.Fatal("an unreadable file was read")
	}
	if err := ledger.Change(t.Context(), func(*memory.Counts) { t.Error("an unreadable file was edited") }); err == nil {
		t.Fatal("an unreadable file was changed")
	}
	raw, err := os.ReadFile(ledger.Path())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(raw, garbage) {
		t.Fatalf("file = %q, want it left as it was", raw)
	}
}

func TestAMissingFileHoldsNoCount(t *testing.T) {
	for name, ledger := range map[string]recallfile.File{"not written yet": ledgerIn(t), "no state file": recallfile.Beside("")} {
		t.Run(name, func(t *testing.T) {
			kept, err := ledger.Read()
			if err != nil {
				t.Fatalf("Read: %v", err)
			}
			if _, known := kept.Of("agents/a"); known {
				t.Fatal("a count is known without a file")
			}
		})
	}
	if err := recallfile.Beside("").Change(t.Context(), func(*memory.Counts) {}); err != nil {
		t.Fatalf("Change without a state file: %v", err)
	}
}
