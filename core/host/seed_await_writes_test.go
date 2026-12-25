package host

import (
	"io"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestOneShotSeedAwaitsItsWritesBeforeItReturns(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		persists := newPersistWrites(ignoreOverrun)
		end := persists.Begin()
		release := time.AfterFunc(200*time.Millisecond, end)
		t.Cleanup(func() { release.Stop() })

		started := time.Now()
		awaitOneShotWrites(clitext.NewMessages(), persists, io.Discard, testLanguage())
		if elapsed := time.Since(started); elapsed != 200*time.Millisecond {
			t.Fatalf("the one-shot seed returned after %v, want the 200ms its write takes", elapsed)
		}
	})
}

func TestOneShotSeedGivesUpOnAStuckWriteAfterItsGrace(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		persists := newPersistWrites(ignoreOverrun)
		end := persists.Begin()
		t.Cleanup(end)
		var warnings strings.Builder

		started := time.Now()
		awaitOneShotWrites(clitext.NewMessages(), persists, &warnings, testLanguage())
		elapsed := time.Since(started)
		if elapsed != persistWriteGrace {
			t.Fatalf("the one-shot seed waited %v for a stuck write, want %v", elapsed, persistWriteGrace)
		}
		if warnings.Len() == 0 {
			t.Fatal("the one-shot seed gave up on a stuck write without a warning")
		}
	})
}
