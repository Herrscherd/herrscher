package daemonstore

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/inflight"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

var errDiskFull = errors.New("disk full")

type disk struct {
	writes  *inflight.Writes
	pending []int
	failure error
}

func (d *disk) write(string, []byte, os.FileMode) error {
	d.pending = append(d.pending, d.writes.Pending())
	return d.failure
}

func ledgerOn(t *testing.T, failure error) (Ledger, *disk) {
	t.Helper()
	writes := inflight.NewWrites(time.Second)
	t.Cleanup(writes.Stop)
	written := &disk{writes: writes, failure: failure}
	return Ledger{Store: state.NewStateWith(filepath.Join(t.TempDir(), "state.json"), written.write), Writes: writes}, written
}

func choicesOf(ledger Ledger) map[string]func() error {
	return map[string]func() error{
		"home":     func() error { return ledger.RecordHome("lobby", "chat") },
		"source":   func() error { return ledger.RecordSource("/src/daemon") },
		"language": func() error { return ledger.RecordLanguage("fr") },
	}
}

func TestEveryChoiceIsKnownAsAWriteOnlyWhileItIsWritten(t *testing.T) {
	ledger, written := ledgerOn(t, nil)
	for name, record := range choicesOf(ledger) {
		written.pending = nil
		if err := record(); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(written.pending) != 1 || written.pending[0] != 1 {
			t.Fatalf("%s: writes in flight during each save = %v, want one save seen as one write", name, written.pending)
		}
		if left := ledger.Writes.Pending(); left != 0 {
			t.Fatalf("%s: %d writes still in flight once saved", name, left)
		}
	}
	store := ledger.Store
	if store.Home.ID != "lobby" || store.SourceDir() != "/src/daemon" || store.OperatorLang != "fr" {
		t.Fatalf("recorded home %+v, source %q, language %q", store.Home, store.SourceDir(), store.OperatorLang)
	}
}

func TestAChoiceThatIsNotSavedIsReportedAndEndsItsWrite(t *testing.T) {
	ledger, _ := ledgerOn(t, errDiskFull)
	for name, record := range choicesOf(ledger) {
		if err := record(); !errors.Is(err, errDiskFull) {
			t.Fatalf("%s: err = %v, want the failure of the disk", name, err)
		}
		if left := ledger.Writes.Pending(); left != 0 {
			t.Fatalf("%s: %d writes still in flight once refused", name, left)
		}
	}
}
