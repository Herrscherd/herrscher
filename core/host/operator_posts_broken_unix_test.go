//go:build !windows

package host

import (
	"os"
	"strings"
	"testing"
	"time"
)

func writeTokenlessLedger(t *testing.T, dir string) {
	t.Helper()
	writeLedger(t, dir, []byte(`[{"gateway":"chat","conversation":"c1","message":"private-5"}]`))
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
