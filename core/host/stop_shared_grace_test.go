package host

import (
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/session/turn"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/warntest"
)

func TestStopLiveSharesOneGraceAcrossBlockedSessions(t *testing.T) {
	var warnings warntest.Buffer
	h := newInflightHub(t, "stuck-"+turn.NewID(), blockedGrace, &warnings)
	stuck := make(chan struct{})
	t.Cleanup(func() { close(stuck) })
	names := []string{"stuck-a", "stuck-b", "stuck-c", "stuck-d", "stuck-e", "stuck-f"}
	for _, name := range names {
		h.live[name] = liveSession{cancel: func() {}, done: stuck, release: func() {}}
	}

	started := time.Now()
	h.stopLive()
	bound := 2*blockedGrace + blockedStopMargin
	if elapsed := time.Since(started); elapsed > bound {
		t.Fatalf("stopLive held %v for %d blocked sessions, past its bound of %v", elapsed.Round(time.Millisecond), len(names), bound)
	}

	awaitSinkQuiet(t, h.sink)
	out := warnings.String()
	for _, name := range names {
		if occurrences := strings.Count(out, sessionOverrunText(h, name)); occurrences != 1 {
			t.Fatalf("session %s was named in the overrun warnings %d times, want 1:\n%s", name, occurrences, out)
		}
	}
}
