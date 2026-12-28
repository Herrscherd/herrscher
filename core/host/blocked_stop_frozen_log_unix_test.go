//go:build !windows

package host

import (
	"log/slog"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/session/turn"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/warntest"
)

func withWarnBudget(limit time.Duration) func(*hubNeeds) {
	return func(needs *hubNeeds) { needs.warnBudget = limit }
}

func TestBlockedStopWithAFrozenJournalStaysWithinItsBound(t *testing.T) {
	const (
		grace  = 100 * time.Millisecond
		budget = 25 * time.Millisecond
		bound  = 3*grace + 7*budget + 2*time.Second
	)
	stops := map[string]func(*hub){
		"StopLive":              func(h *hub) { h.presence.StopLive() },
		"closeAndRemoveSockets": func(h *hub) { obs.LogCleanup(h.closeAndRemoveSockets()) },
	}
	for path, stop := range stops {
		t.Run(path, func(t *testing.T) {
			name := "inflight-" + turn.NewID()
			frozen := warntest.FreezeLogOn(t, "")
			frozenLine := warntest.Background(func() { slog.Warn("frozen line") })
			warntest.Await(t, frozen.Entered, "the frozen journal never received a line")
			warnings := warntest.NewGate(name)
			t.Cleanup(warnings.Open)
			h := newInflightHub(t, name, grace, warnings, withWarnBudget(budget), func(needs *hubNeeds) { needs.listen = listenBroken })
			reconciled := warntest.Background(func() { h.presence.Reconcile(t.Context()) })
			warnings.AwaitWrite(t)
			started := time.Now()
			returned := warntest.Background(func() { stop(h) })
			t.Cleanup(func() {
				warnings.Open()
				frozen.Thaw()
				warntest.Await(t, returned, "the stop did not return once the frozen journal was thawed")
				warntest.Await(t, reconciled, "reconciling did not return once the frozen journal was thawed")
				warntest.Await(t, frozenLine, "the frozen journal line did not return once thawed")
			})
			select {
			case <-returned:
			case <-time.After(bound):
				t.Fatalf("a frozen journal held the stop past its bound of %v", bound)
			}
			if elapsed := time.Since(started); elapsed > bound {
				t.Fatalf("a frozen journal held the stop for %v, past its bound of %v", elapsed.Round(time.Millisecond), bound)
			}
		})
	}
}
