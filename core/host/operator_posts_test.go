package host

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/internal/operatorpost"
)

func ledgerFile(dir string) string {
	return filepath.Join(dir, connectors.OperatorPostsFile)
}

func notedPosts(t *testing.T, dir string) []operatorpost.Record {
	t.Helper()
	raw, err := os.ReadFile(ledgerFile(dir))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatalf("read the ledger: %v", err)
	}
	var records []operatorpost.Record
	if err := json.Unmarshal(raw, &records); err != nil {
		t.Fatalf("decode the ledger: %v", err)
	}
	return records
}

func notePosts(t *testing.T, dir string, records ...operatorpost.Record) {
	t.Helper()
	raw, err := json.Marshal(records)
	if err != nil {
		t.Fatalf("encode the ledger: %v", err)
	}
	writeLedger(t, dir, raw)
}

func writeTokenlessLedger(t *testing.T, dir string) {
	t.Helper()
	writeLedger(t, dir, []byte(`[{"gateway":"chat","conversation":"c1","message":"private-5"}]`))
}

func writeLedger(t *testing.T, dir string, raw []byte) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ledgerFile(dir), raw, 0o600); err != nil {
		t.Fatal(err)
	}
}

func breakLedger(t *testing.T, dir string) {
	t.Helper()
	if err := os.RemoveAll(ledgerFile(dir)); err != nil {
		t.Error(err)
	}
	if err := os.MkdirAll(ledgerFile(dir), 0o700); err != nil {
		t.Error(err)
	}
}

func awaitLinkNoted(t *testing.T, dir string) {
	t.Helper()
	awaitSignal(t, pollEvery(t, 5*time.Millisecond), "the link to be noted with its message", func() bool {
		raw, err := os.ReadFile(ledgerFile(dir))
		return err == nil && strings.Contains(string(raw), "private-1")
	})
}
