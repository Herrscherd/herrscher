package warnsink

import (
	"log/slog"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/testsupport/warntest"
)

func TestBoundedLogWritesTheBilanBeforeThePendingNotes(t *testing.T) {
	frozen := warntest.FreezeLogOn(t, "blocked line")
	log := boundedLog{logger: slog.Default()}
	log.reserve("blocked", func(logger *slog.Logger) { logger.Warn("blocked line") })
	warntest.Await(t, frozen.Entered, "the first line never reached the blocked log")
	log.reserve("queued", func(logger *slog.Logger) { logger.Warn("queued line") })
	log.count(tally{lost: 2, unconfirmed: 1})
	frozen.Thaw()
	awaitLogIdle(t, &log)
	out := frozen.Logs.String()
	bilan := strings.Index(out, "not all confirmed")
	queued := strings.Index(out, "queued line")
	if bilan < 0 || queued < 0 || bilan > queued {
		t.Fatalf("the bilan must be written before the notes pending earlier: bilan at %d, queued line at %d: %q", bilan, queued, out)
	}
}

func TestBoundedLogKeepsItsSummaryStateBounded(t *testing.T) {
	logs := warntest.CaptureDefaultLog(t)
	log := boundedLog{logger: slog.Default()}
	gate, openGate := gateUntilCleanup(t)
	gateEntered := make(chan struct{})
	log.reserve("gate", func(*slog.Logger) { close(gateEntered); <-gate })
	warntest.Await(t, gateEntered, "the gate line never reached the log")
	for range 500 {
		log.count(tally{lost: 1, unconfirmed: 0})
		log.count(tally{lost: 0, unconfirmed: 1})
		log.reserve("still-running", func(logger *slog.Logger) { logger.Warn("still running line") })
	}
	log.mu.Lock()
	sum, notes := log.tally, len(log.notes)
	log.mu.Unlock()
	if sum != (tally{lost: 500, unconfirmed: 500}) || notes != 1 {
		t.Fatalf("the pending summaries hold %+v and %d notes, want one sum of 500 and 500 and one note", sum, notes)
	}
	openGate()
	awaitLogIdle(t, &log)
	out := logs.String()
	if got := strings.Count(out, "not all confirmed"); got != 1 {
		t.Fatalf("%d bilan lines were written, want the 1000 deltas in one line: %q", got, out)
	}
	if got := strings.Count(out, "still running line"); got != 1 {
		t.Fatalf("%d notes were written for one key, want 1: %q", got, out)
	}
	line := warntest.NotConfirmedLines(out)[0]
	if warntest.Field(line, "lost") != "500" || warntest.Field(line, "unconfirmed") != "500" {
		t.Fatalf("the bilan line is %q, want lost=500 unconfirmed=500", line)
	}
}
