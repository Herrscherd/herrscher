package sessionforge_test

import (
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"

	"github.com/Herrscherd/herrscher/core/internal/forge/forgefake"
)

func TestWatchThatCannotStartRefusesTheSessionWithoutAGroup(t *testing.T) {
	dir := sessionforgetest.Clone(t)
	st := sessionforgetest.State(t, dir, "")
	sessionforgetest.AddSession(t, st, "beta", dir, forgefake.Number)
	client := &countingForge{Fake: openPull()}
	w, _ := newWatcher(t, st, client, sessionforgetest.NewClock(time.Unix(0, 0)))
	w.DropLimit()
	logs := captureLogs(t)
	ctx := watchContext(t)

	w.Scan(ctx)

	waitUntil(t, "beta to be refused and no longer followed", func() bool {
		_, refused := w.RefusedUntil("beta")
		_, followed := w.Following("beta")
		return refused && !followed
	})
	if groups := w.Groups(); groups != 0 {
		t.Fatalf("groups = %d, want 0 when the watch cannot start", groups)
	}
	if !strings.Contains(logs.String(), "session pull request watch not started") {
		t.Fatalf("the failed start is not logged, logs = %q", logs.String())
	}
}
