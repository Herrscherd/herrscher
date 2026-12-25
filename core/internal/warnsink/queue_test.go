package warnsink

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/warntest"
)

func TestWarningSinkDoesNotBlockWritersAndCountsDrops(t *testing.T) {
	writer := warntest.NewGate("blocked")
	t.Cleanup(writer.Open)
	sink := newTestSink(t, writer, englishLostLine, discardLogger())
	if _, err := sink.Write([]byte("blocked\n")); !errors.Is(err, ErrLate) {
		t.Fatalf("write returned %v, want ErrLate", err)
	}
	writer.AwaitWrite(t)

	const writes = 1000
	returned := warntest.Background(func() {
		for range writes {
			if _, err := sink.Write([]byte("warning\n")); !isWarningOutcome(err) {
				t.Error(err)
			}
		}
	})
	warntest.Await(t, returned, "writes blocked behind a stuck writer")

	if dropped, want := droppedWarnings(sink), writes-queueLimit; dropped != want {
		t.Fatalf("dropped %d of %d writes behind a stuck writer, want exactly %d: the queue holds %d and the blocked write is in flight", dropped, writes, want, queueLimit)
	}
}

func TestWarningSinkReportsHowManyWarningsItLostWhenTheWriterUnblocks(t *testing.T) {
	for _, c := range []struct {
		name string
		lang i18n.Language
	}{
		{name: "english", lang: i18n.English},
		{name: "french", lang: i18n.French},
	} {
		t.Run(c.name, func(t *testing.T) {
			assertLostSummaryFollowsUnblock(t, c.lang)
		})
	}
}

func assertLostSummaryFollowsUnblock(t *testing.T, lang i18n.Language) {
	t.Helper()
	writer := warntest.NewGate("blocked")
	sink := newTestSink(t, writer, lostLineIn(lang), discardLogger(), withWriteBudget(asyncWaitGuard))
	stallOnBlockedLine(t, sink, writer)
	fillQueueBehindBlockedWrite(t, sink)
	const lost = 10
	writeOverflow(t, sink, lost)
	if got := droppedWarnings(sink); got != lost {
		t.Fatalf("dropped %d warnings behind a full queue, want %d", got, lost)
	}

	writer.Open()
	window := within(10 * time.Second)
	if !sink.Flush(window) {
		t.Fatal("the sink did not drain once the writer unblocked")
	}
	want := lostLineIn(lang)(lost) + "\n"
	if !strings.HasPrefix(writer.Out.String(), "blocked\n"+want) {
		t.Fatalf("the summary of the %d lost warnings does not follow the write that unblocked:\n%s", lost, writer.Out.String())
	}
	if strings.Contains(writer.Out.String(), "overflow") {
		t.Fatal("a dropped warning reached the output")
	}
}

func TestLostSummaryUsesTheSingularForOneWarning(t *testing.T) {
	for _, c := range []struct {
		name string
		lang i18n.Language
		lost int
		want string
	}{
		{name: "english one", lang: i18n.English, lost: 1, want: "herrscher serve: 1 warning lost"},
		{name: "english many", lang: i18n.English, lost: 2, want: "herrscher serve: 2 warnings lost"},
		{name: "french one", lang: i18n.French, lost: 1, want: "herrscher serve : 1 avertissement perdu"},
		{name: "french many", lang: i18n.French, lost: 2, want: "herrscher serve : 2 avertissements perdus"},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := lostLineIn(c.lang)(c.lost)
			if !strings.HasPrefix(got, c.want) {
				t.Fatalf("summary of %d lost warnings = %q, want it to start with %q", c.lost, got, c.want)
			}
		})
	}
}

func TestWarningSinkRefusesWritesAfterCloseAndCountsThem(t *testing.T) {
	var out warntest.Buffer
	sink := newTestSink(t, &out, englishLostLine, discardLogger())
	if _, err := sink.Write([]byte("before\n")); err != nil {
		t.Fatal(err)
	}
	sink.Close()
	if _, err := sink.Write([]byte("after\n")); !errors.Is(err, ErrAbandoned) {
		t.Fatalf("a write after Close returned %v, want ErrAbandoned: the bilan is sealed", err)
	}
	if got := out.String(); got != "before\n" {
		t.Fatalf("output after Close = %q, want only the write before it", got)
	}
	if got := droppedWarnings(sink); got != 1 {
		t.Fatalf("dropped %d warnings after Close, want 1", got)
	}
}

func TestWarningSinkAfterCloseIsBoundedByAStalledWriter(t *testing.T) {
	writer := warntest.NewGate("stuck")
	t.Cleanup(writer.Open)
	sink := newTestSink(t, writer, englishLostLine, discardLogger())
	sink.Close()

	started := time.Now()
	if _, err := sink.Write([]byte("stuck\n")); !errors.Is(err, ErrAbandoned) {
		t.Fatalf("a write behind a stalled writer after Close returned %v, want ErrAbandoned", err)
	}
	if elapsed := time.Since(started); elapsed > time.Second {
		t.Fatalf("a write after Close held %v behind a stalled writer, want under 1s", elapsed.Round(time.Millisecond))
	}
}

func TestWarningSinkFlushIsBoundedByAStalledWriter(t *testing.T) {
	writer := warntest.NewGate("stuck")
	t.Cleanup(writer.Open)
	sink := newTestSink(t, writer, englishLostLine, discardLogger())
	if _, err := sink.Write([]byte("stuck\n")); !errors.Is(err, ErrLate) {
		t.Fatalf("write returned %v, want ErrLate", err)
	}
	window := within(5 * time.Second)

	started := time.Now()
	if sink.Flush(window) {
		t.Fatal("flush reported drained behind a stalled writer")
	}
	if elapsed := time.Since(started); elapsed > time.Second {
		t.Fatalf("flush held %v behind a stalled writer with a 5s grace, want under 1s", elapsed.Round(time.Millisecond))
	}
}

type slowAfterGateWriter struct {
	*warntest.Gate

	pace time.Duration
}

func (w *slowAfterGateWriter) Write(data []byte) (int, error) {
	time.Sleep(w.pace)
	return w.Gate.Write(data)
}

func TestWarningSinkFlushUsesTheWholeWindowOnceAStalledWriterMovesAgain(t *testing.T) {
	gated := warntest.NewGate("blocked")
	t.Cleanup(gated.Open)
	writer := &slowAfterGateWriter{Gate: gated, pace: 50 * time.Millisecond}
	const budget = time.Second
	sink := newTestSink(t, writer, englishLostLine, discardLogger(), withWriteBudget(budget))
	stallOnBlockedLine(t, sink, gated)
	const queued = 30
	for range queued {
		if _, err := sink.Write([]byte("item\n")); !errors.Is(err, ErrLate) {
			t.Fatalf("write returned %v, want ErrLate", err)
		}
	}
	window := within(asyncWaitGuard)

	gated.Open()
	if !sink.Flush(window) {
		t.Fatalf("flush gave up after the %v write budget while the writer was moving again", budget)
	}
	if got := strings.Count(gated.Out.String(), "item\n"); got != queued {
		t.Fatalf("flush returned with %d of %d queued warnings written", got, queued)
	}
}

func TestWarningSinkCountsAnOversizedEntryAsLost(t *testing.T) {
	var out warntest.Buffer
	sink := newTestSink(t, &out, englishLostLine, discardLogger())
	oversized := bytes.Repeat([]byte("x"), entryBytes+1)
	if _, err := sink.Write(oversized); !errors.Is(err, ErrAbandoned) {
		t.Fatalf("write returned %v, want ErrAbandoned", err)
	}
	if got := droppedWarnings(sink); got != 1 {
		t.Fatalf("dropped %d entries for one oversized warning, want 1", got)
	}
	awaitQueued(t, sink.Enqueue([]byte("after\n")))
	if want := englishLostLine(1) + "\nafter\n"; out.String() != want {
		t.Fatalf("output = %q, want the summary of the lost warning then the next one %q", out.String(), want)
	}
}

func TestWarningSinkCountsAnEntryOverTheByteBudgetAsLost(t *testing.T) {
	writer := warntest.NewGate("blocked")
	t.Cleanup(writer.Open)
	sink := newTestSink(t, writer, englishLostLine, discardLogger())
	if _, err := sink.Write([]byte("blocked\n")); !errors.Is(err, ErrLate) {
		t.Fatalf("write returned %v, want ErrLate", err)
	}
	writer.AwaitWrite(t)
	entry := bytes.Repeat([]byte("y"), entryBytes)
	for range queueBytes / entryBytes {
		if _, err := sink.Write(entry); !errors.Is(err, ErrLate) {
			t.Fatalf("write returned %v, want ErrLate", err)
		}
	}
	if got := droppedWarnings(sink); got != 0 {
		t.Fatalf("dropped %d entries within the byte budget, want 0", got)
	}
	if _, err := sink.Write(entry); !errors.Is(err, ErrAbandoned) {
		t.Fatalf("write returned %v, want ErrAbandoned", err)
	}
	if got := droppedWarnings(sink); got != 1 {
		t.Fatalf("dropped %d entries past the byte budget, want 1", got)
	}
}

func TestLateWritesBehindAFrozenWriterAreLostWithoutAGoroutine(t *testing.T) {
	writer := warntest.NewGate("stuck")
	t.Cleanup(writer.Open)
	sink := newTestSink(t, writer, englishLostLine, discardLogger())
	if _, err := sink.Write([]byte("stuck\n")); !errors.Is(err, ErrLate) {
		t.Fatalf("write returned %v, want ErrLate", err)
	}
	writer.AwaitWrite(t)
	sink.Close()

	before := warntest.GoroutinesCreatedIn("warnsink/sink.go")
	for range 20 {
		if _, err := sink.Write([]byte("stuck late\n")); !errors.Is(err, ErrAbandoned) {
			t.Fatalf("a late write behind a frozen writer returned %v, want ErrAbandoned", err)
		}
	}
	if grown := warntest.GoroutinesCreatedIn("warnsink/sink.go") - before; grown > 1 {
		t.Fatalf("20 late writes that never got the writer added %d goroutines, want at most the one bounded log writer", grown)
	}
	if dropped := droppedWarnings(sink); dropped != 20 {
		t.Fatalf("%d late writes were abandoned without being counted as lost, want 20", dropped)
	}
	writer.Open()
	awaitSinkLog(t, sink)
	waitUntil(t, "the goroutines of the late writes to end once the writer is released", func() bool {
		return warntest.GoroutinesCreatedIn("warnsink/sink.go") <= before
	})
}

func TestLateWriteKeepsTheBytesItWasGiven(t *testing.T) {
	writer := warntest.NewGate("LATEMSG")
	t.Cleanup(writer.Open)
	sink := newTestSink(t, writer, englishLostLine, discardLogger())
	buf := []byte("LATEMSG\n")
	if _, err := sink.Write(buf); !errors.Is(err, ErrLate) {
		t.Fatalf("a late write behind a frozen writer returned %v, want ErrLate", err)
	}
	buf[0] = 'X'
	writer.Open()
	awaitWarning(t, &writer.Out, "LATEMSG\n")
	if strings.Contains(writer.Out.String(), "XATEMSG") {
		t.Fatalf("the late write reached the output with the caller's later edit: %q", writer.Out.String())
	}
	if dropped := droppedWarnings(sink); dropped != 0 {
		t.Fatalf("an unconfirmed write was counted as lost: dropped %d, want 0", dropped)
	}
}

func awaitQueued(t *testing.T, await Await) {
	t.Helper()
	if err := awaitWritten(t, await); err != nil {
		t.Fatalf("queued write returned %v, want it written", err)
	}
}

func awaitWritten(t *testing.T, await Await) error {
	t.Helper()
	budget, stop := Budget(asyncWaitGuard)
	defer stop()
	return await(budget)
}

func TestFailedSummaryStaysUnreportedUntilItIsWritten(t *testing.T) {
	writer := newSummaryRefusingWriter(false)
	sink := newTestSink(t, writer, englishLostLine, discardLogger())
	if _, err := sink.Write(bytes.Repeat([]byte("x"), entryBytes+1)); !errors.Is(err, ErrAbandoned) {
		t.Fatalf("write returned %v, want ErrAbandoned", err)
	}
	awaitQueued(t, sink.Enqueue([]byte("first\n")))
	awaitQueued(t, sink.Enqueue([]byte("second\n")))
	want := "first\n" + englishLostLine(1) + "\nsecond\n"
	if got := writer.out.String(); got != want {
		t.Fatalf("output = %q, want %q: a refused summary is written again before the next warning", got, want)
	}
}

func TestQueuedWriterErrorIsCountedLostBeforeTheNextWrite(t *testing.T) {
	writer := &refusingEntryWriter{marker: "REFUSED"}
	sink := newTestSink(t, writer, englishLostLine, discardLogger(), withIdleWait(asyncWaitGuard))
	if err := awaitWritten(t, sink.Enqueue([]byte("REFUSED\n"))); !errors.Is(err, errEntryRefused) {
		t.Fatalf("the refused queued warning returned %v, want the writer's error", err)
	}
	awaitQueued(t, sink.Enqueue([]byte("after\n")))
	sink.Close()
	if want := englishLostLine(1) + "\nafter\n"; writer.out.String() != want {
		t.Fatalf("output = %q, want %q: the refused queued warning must be counted lost and announced before the next write", writer.out.String(), want)
	}
}
