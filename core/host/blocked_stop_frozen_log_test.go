package host

import (
	"log/slog"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/session/turn"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/warntest"
)

func TestBlockedStopWithAFrozenJournalStaysWithinItsBound(t *testing.T) {
	for _, c := range blockedWriterCases(fastWarningBudget) {
		for _, path := range c.paths {
			t.Run(c.name+"/"+path.name, func(t *testing.T) {
				name := "inflight-" + turn.NewID()
				frozen := warntest.FreezeLogOn(t, "")
				frozenLine := warntest.Background(func() { slog.Warn("frozen line") })
				warntest.Await(t, frozen.Entered, "the frozen journal never received a line")
				warnings := warntest.NewGate(name)
				t.Cleanup(warnings.Open)
				h := c.start(t, name, blockedGrace, warnings)
				started := time.Now()
				returned := warntest.Background(func() { path.run(h, name) })
				t.Cleanup(func() {
					warnings.Open()
					frozen.Thaw()
					warntest.Await(t, returned, "the stop path did not return once the frozen journal was thawed")
					warntest.Await(t, frozenLine, "the frozen journal line did not return once thawed")
				})
				select {
				case <-returned:
				case <-time.After(c.bound):
					t.Fatalf("a frozen journal held the stop past its bound of %v", c.bound)
				}
				if elapsed := time.Since(started); elapsed > c.bound {
					t.Fatalf("a frozen journal held the stop for %v, past its bound of %v", elapsed.Round(time.Millisecond), c.bound)
				}
			})
		}
	}
}
