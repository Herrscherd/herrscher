package host

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/statedir"
	"github.com/Herrscherd/herrscher/core/usage"
	"github.com/Herrscherd/herrscher/internal/filelock"
)

func TestUsageRecordIsWrittenWhenTheTurnIsCancelledWhileTheDayIsLocked(t *testing.T) {
	partDir := t.TempDir()
	now := time.Now().UTC()
	ledger := localUsageLedger(partDir, state.NewState(filepath.Join(t.TempDir(), "state.json")), clitext.NewMessages(), io.Discard, discardLogger())
	lockPath := filepath.Join(partDir, "usage.locks", now.Format(time.DateOnly)+".jsonl.lock")
	if err := os.MkdirAll(filepath.Dir(lockPath), 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	lockRoot, err := os.OpenRoot(filepath.Dir(lockPath))
	if err != nil {
		t.Fatalf("open lock dir: %v", err)
	}
	t.Cleanup(func() {
		if closeErr := lockRoot.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	release, err := filelock.AcquireIn(t.Context(), lockRoot, filepath.Base(lockPath))
	if err != nil {
		t.Fatalf("lock: %v", err)
	}
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	lang := func() i18n.Language { return i18n.English }
	done := make(chan struct{})
	go func() {
		defer close(done)
		ledger.record(cancelled, newPersistWrites(), lang, state.Session{Person: authz.LocalPersonID, Name: "solo"}, []usage.Record{{Time: now, In: 3}})
	}()
	select {
	case <-done:
		release()
		t.Fatal("record returned while the day lock was held: the usage of the cancelled turn was abandoned")
	case <-time.After(200 * time.Millisecond):
	}
	release()
	<-done
	records, err := usage.Ledger{Dir: statedir.UsageIn(partDir), Now: time.Now, Log: discardLogger()}.Records(usage.Range24h)
	if err != nil {
		t.Fatalf("Records: %v", err)
	}
	if len(records) != 1 {
		t.Fatalf("records = %d, want the usage of the cancelled turn written once the day is free", len(records))
	}
}
