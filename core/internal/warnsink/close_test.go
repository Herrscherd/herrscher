package warnsink

import (
	"bytes"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/testsupport/warntest"
)

func TestCloseReportsTheFinalCountWhenItsSummaryCannotBeWritten(t *testing.T) {
	logs := warntest.CaptureDefaultLog(t)
	writer := warntest.NewGate("frozen")
	t.Cleanup(writer.Open)
	sink := newTestSink(t, writer, englishLostLine, slog.Default())
	if _, err := sink.Write([]byte("frozen\n")); !errors.Is(err, ErrLate) {
		t.Fatalf("write returned %v, want ErrLate", err)
	}
	writer.AwaitWrite(t)
	if err := sink.Announce("HOLD"); !errors.Is(err, ErrAbandoned) {
		t.Fatalf("the announce behind the frozen writer returned %v, want ErrAbandoned", err)
	}
	if _, err := sink.Write(bytes.Repeat([]byte("x"), entryBytes+1)); !errors.Is(err, ErrAbandoned) {
		t.Fatalf("write returned %v, want ErrAbandoned", err)
	}
	sink.Close()
	awaitSinkLog(t, sink)
	line := firstNotConfirmed(logs.String())
	if warntest.Field(line, "lost") != "2" || warntest.Field(line, "unconfirmed") != "1" {
		t.Fatalf("Close logged %q, want lost=2 and unconfirmed=1: the announce and the oversized warning are lost, the frozen write is unconfirmed", line)
	}
}

func TestOverrunBehindAFrozenDrainIsLostOrUnconfirmedAtClose(t *testing.T) {
	logs := warntest.CaptureDefaultLog(t)
	writer := warntest.NewGate("frozen")
	t.Cleanup(writer.Open)
	sink := newTestSink(t, writer, englishLostLine, slog.Default())
	if _, err := sink.Write([]byte("frozen\n")); !errors.Is(err, ErrLate) {
		t.Fatalf("write returned %v, want ErrLate", err)
	}
	writer.AwaitWrite(t)
	before := droppedWarnings(sink)
	if err := sink.Announce("OVERRUN"); !errors.Is(err, ErrAbandoned) && !errors.Is(err, ErrLate) {
		t.Fatalf("the overrun behind a frozen drain returned %v", err)
	}
	sink.Close()
	lost := droppedWarnings(sink) - before
	awaitSinkLog(t, sink)
	unconfirmed := unconfirmedAtClose(t, logs.String())
	if lost == 0 && unconfirmed == 0 {
		t.Fatal("the overrun behind a frozen drain was neither counted lost nor reported unconfirmed at Close")
	}
	if lost > 0 && strings.Contains(writer.Out.String(), "OVERRUN") {
		t.Fatalf("the overrun was counted lost and written: %q", writer.Out.String())
	}
}

func TestSummaryInFlightAtCloseIsReportedAsLostAndUnconfirmed(t *testing.T) {
	logs := warntest.CaptureDefaultLog(t)
	writer := warntest.NewGate("lost")
	t.Cleanup(writer.Open)
	sink := newTestSink(t, writer, englishLostLine, slog.Default())
	if _, err := sink.Write(bytes.Repeat([]byte("x"), entryBytes+1)); !errors.Is(err, ErrAbandoned) {
		t.Fatalf("write returned %v, want ErrAbandoned", err)
	}
	if _, err := sink.Write([]byte("A\n")); !errors.Is(err, ErrLate) {
		t.Fatalf("write returned %v, want ErrLate", err)
	}
	writer.AwaitWrite(t)
	sink.Close()
	awaitSinkLog(t, sink)
	line := firstNotConfirmed(logs.String())
	if warntest.Field(line, "lost") != "1" || unconfirmedAtClose(t, logs.String()) < 1 {
		t.Fatalf("Close logged %q, want lost=1 and unconfirmed>=1: the summary in flight already names the oversized warning, only the queued A is left for the bilan", line)
	}
}

func TestSummaryAcceptedAfterCloseDoesNotCountLossesTwice(t *testing.T) {
	logs := warntest.CaptureDefaultLog(t)
	writer := warntest.NewGate("lost")
	t.Cleanup(writer.Open)
	sink := newTestSink(t, writer, englishLostLine, slog.Default())
	if _, err := sink.Write(bytes.Repeat([]byte("x"), entryBytes+1)); !errors.Is(err, ErrAbandoned) {
		t.Fatalf("write returned %v, want ErrAbandoned", err)
	}
	if _, err := sink.Write([]byte("A\n")); !errors.Is(err, ErrLate) {
		t.Fatalf("write returned %v, want ErrLate", err)
	}
	writer.AwaitWrite(t)
	sink.Close()
	writer.Open()
	waitUntil(t, "the summary to be accepted after the bilan", func() bool {
		return ask(sink, func() bool { return sink.inflight == nil })
	})
	if got := strings.Count(writer.Out.String(), englishLostLine(1)+"\n"); got != 1 {
		t.Fatalf("the summary reached the output %d times, want once: %q", got, writer.Out.String())
	}
	awaitLogIdle(t, &sink.log)
	lines := warntest.NotConfirmedLines(logs.String())
	if len(lines) != 1 || warntest.Field(lines[0], "lost") != "1" {
		t.Fatalf("the bilan logged %q, want only the queued A (lost=1): the oversized warning is already named by the summary that Close let through", lines)
	}
	if _, err := sink.Write(bytes.Repeat([]byte("y"), entryBytes+1)); !errors.Is(err, ErrAbandoned) {
		t.Fatalf("write returned %v, want ErrAbandoned", err)
	}
	awaitSinkLog(t, sink)
	lines = warntest.NotConfirmedLines(logs.String())
	if len(lines) != 2 || warntest.Field(lines[1], "lost") != "1" || warntest.Field(lines[1], "unconfirmed") != "0" {
		t.Fatalf("logged %q, want the bilan then lost=1 unconfirmed=0 for the new loss alone", lines)
	}
}

func TestCloseWaitsForAWriteThatFinishesWithinTheBudget(t *testing.T) {
	logs := warntest.CaptureDefaultLog(t)
	writer := warntest.NewGate("frozen")
	t.Cleanup(writer.Open)
	sink := newTestSink(t, writer, englishLostLine, slog.Default())
	_ = sink.Enqueue([]byte("frozen\n"))
	writer.AwaitWrite(t)
	closed := make(chan struct{})
	go func() {
		defer close(closed)
		sink.Close()
	}()
	waitUntil(t, "Close to wait on the frozen write", func() bool { return isClosing(sink) })
	writer.Open()
	warntest.Await(t, closed, "Close did not return once the write finished")
	awaitSinkLog(t, sink)
	if lines := warntest.NotConfirmedLines(logs.String()); len(lines) != 0 {
		t.Fatalf("Close logged %q, want nothing: the write finished inside the budget, so Close must wait for it", lines)
	}
	if !strings.Contains(writer.Out.String(), "frozen") {
		t.Fatalf("the queued warning was not written, output %q", writer.Out.String())
	}
}

func TestCloseBehindAFrozenWriterWaitsItsConfiguredBudgetNotTheDefault(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		logs := warntest.CaptureDefaultLog(t)
		budget := time.Millisecond
		writer := warntest.NewGate("frozen")
		t.Cleanup(writer.Open)
		sink := newTestSink(t, writer, englishLostLine, slog.Default(), withWriteBudget(budget))
		_ = sink.Enqueue([]byte("frozen\n"))
		writer.AwaitWrite(t)
		started := time.Now()
		sink.Close()
		elapsed := time.Since(started)
		if elapsed < budget {
			t.Fatalf("Close behind a frozen writer returned after %v, want at least its configured write budget %v: it must wait for the frozen write up to that budget", elapsed.Round(time.Millisecond), budget)
		}
		if elapsed >= WriteBudget {
			t.Fatalf("Close behind a frozen writer held %v with a write budget of %v, want it under the default budget %v it must not fall back to", elapsed.Round(time.Millisecond), budget, WriteBudget)
		}
		awaitSinkLog(t, sink)
		if n := strings.Count(logs.String(), englishStillRunningLine()); n != 1 {
			t.Fatalf("Close returned with the frozen write still running and logged the note %d times, want once: it waits its budget then names the write: %q", n, logs.String())
		}
	})
}

func TestCloseNamesAnUnconfirmedWriteEvenWhenNothingWasLost(t *testing.T) {
	logs := warntest.CaptureDefaultLog(t)
	writer := warntest.NewGate("frozen")
	t.Cleanup(writer.Open)
	sink := newTestSink(t, writer, englishLostLine, slog.Default())
	if _, err := sink.Write([]byte("frozen\n")); !errors.Is(err, ErrLate) {
		t.Fatalf("write returned %v, want ErrLate", err)
	}
	writer.AwaitWrite(t)
	sink.Close()
	awaitSinkLog(t, sink)
	line := firstNotConfirmed(logs.String())
	if warntest.Field(line, "lost") != "0" || warntest.Field(line, "unconfirmed") != "1" {
		t.Fatalf("Close logged %q, want lost=0 and unconfirmed=1: the frozen write is in flight and nothing was dropped", line)
	}
}

func TestQueuedBehindAFrozenWriterIsLostAtCloseAndNeverWritten(t *testing.T) {
	logs := warntest.CaptureDefaultLog(t)
	writer := warntest.NewGate("frozen")
	t.Cleanup(writer.Open)
	sink := newTestSink(t, writer, englishLostLine, slog.Default())
	if _, err := sink.Write([]byte("frozen\n")); !errors.Is(err, ErrLate) {
		t.Fatalf("write returned %v, want ErrLate", err)
	}
	writer.AwaitWrite(t)
	if _, err := sink.Write([]byte("QUEUEDMSG\n")); !errors.Is(err, ErrLate) {
		t.Fatalf("write returned %v, want ErrLate", err)
	}
	sink.Close()
	if got := droppedWarnings(sink); got != 1 {
		t.Fatalf("dropped %d warnings at Close, want 1: the queued warning was never handed to the writer", got)
	}
	awaitSinkLog(t, sink)
	line := firstNotConfirmed(logs.String())
	if warntest.Field(line, "lost") != "1" || warntest.Field(line, "unconfirmed") != "1" {
		t.Fatalf("Close logged %q, want lost=1 and unconfirmed=1", line)
	}
	writer.Open()
	awaitWarning(t, &writer.Out, "frozen\n")
	awaitSinkQuiet(t, sink)
	if strings.Contains(writer.Out.String(), "QUEUEDMSG") {
		t.Fatalf("a warning counted as lost reached the output: %q", writer.Out.String())
	}
}

func TestInFlightWriteFailingAfterCloseIsAnnouncedAsADelta(t *testing.T) {
	writer := newFirstWriteRefused()
	logs := warntest.CaptureDefaultLog(t, func(line string) {
		if strings.Contains(line, "not all confirmed") {
			writer.unblock()
		}
	})
	t.Cleanup(writer.unblock)
	sink := newTestSink(t, writer, englishLostLine, slog.Default())
	if _, err := sink.Write([]byte("INFLIGHT\n")); !errors.Is(err, ErrLate) {
		t.Fatalf("write returned %v, want ErrLate", err)
	}
	warntest.Await(t, writer.entered, "the warning was never handed to the writer")
	sink.Close()
	awaitSinkLog(t, sink)
	lines := warntest.NotConfirmedLines(logs.String())
	if len(lines) != 2 || warntest.Field(lines[0], "lost") != "0" || warntest.Field(lines[0], "unconfirmed") != "1" || warntest.Field(lines[1], "lost") != "1" || warntest.Field(lines[1], "unconfirmed") != "0" {
		t.Fatalf("Close logged %q, want the bilan (lost=0 unconfirmed=1) then one delta (lost=1 unconfirmed=0) once the in-flight write failed: the failure after the bilan is a new loss, announced once", lines)
	}
}

func TestRefusedWriteAfterTheBilanIsLoggedBeforeCloseReturns(t *testing.T) {
	writer := newFirstWriteRefused()
	t.Cleanup(writer.unblock)
	var sink *Sink
	var afterErr error
	logger, logs := warntest.NewLogger(func(line string) {
		if strings.Contains(line, "not all confirmed") && warntest.Field(line, "unconfirmed") == "1" {
			_, afterErr = sink.Write([]byte("AFTER\n"))
		}
	})
	sink = newTestSink(t, writer, englishLostLine, logger)
	_ = sink.Enqueue([]byte("INFLIGHT\n"))
	warntest.Await(t, writer.entered, "the warning was never handed to the writer")
	sink.Close()
	if !errors.Is(afterErr, ErrAbandoned) {
		t.Fatalf("a write admitted after the bilan returned %v, want ErrAbandoned", afterErr)
	}
	lines := warntest.NotConfirmedLines(logs.String())
	if len(lines) != 2 || warntest.Field(lines[0], "unconfirmed") != "1" || warntest.Field(lines[1], "lost") != "1" || warntest.Field(lines[1], "unconfirmed") != "0" {
		t.Fatalf("Close returned with %q logged, want the bilan (unconfirmed=1) then the refused write (lost=1 unconfirmed=0)", lines)
	}
	writer.unblock()
	waitUntil(t, "the delta of the older write once its writer is released", func() bool {
		return len(warntest.NotConfirmedLines(logs.String())) == 3
	})
	lines = warntest.NotConfirmedLines(logs.String())
	if warntest.Field(lines[2], "lost") != "1" || warntest.Field(lines[2], "unconfirmed") != "0" {
		t.Fatalf("the delta of the older write is %q, want lost=1 unconfirmed=0 once the writer returned", lines[2])
	}
	if strings.Contains(writer.out.String(), "AFTER") {
		t.Fatalf("a write refused after the bilan reached the output: %q", writer.out.String())
	}
}

func TestEntryAdmittedWhileCloseWaitsIsCountedOnceByTheBilan(t *testing.T) {
	logs := warntest.CaptureDefaultLog(t)
	writer := warntest.NewGate("frozen")
	t.Cleanup(writer.Open)
	sink := newTestSink(t, writer, englishLostLine, slog.Default(), withIdleWait(2*time.Second))
	_ = sink.Enqueue([]byte("frozen\n"))
	writer.AwaitWrite(t)

	closed := warntest.Background(sink.Close)
	waitUntil(t, "Close to begin while the frozen write is in flight", func() bool { return isClosing(sink) })
	queued := sink.Enqueue([]byte("QUEUEDMSG\n"))
	if err := queued(expiresAfter(10 * time.Second)); !errors.Is(err, ErrAbandoned) {
		t.Fatalf("an entry admitted while Close waited returned %v, want ErrAbandoned once the bilan sealed", err)
	}
	warntest.Await(t, closed, "Close did not return")

	awaitSinkLog(t, sink)
	lines := warntest.NotConfirmedLines(logs.String())
	if len(lines) != 1 || warntest.Field(lines[0], "lost") != "1" || warntest.Field(lines[0], "unconfirmed") != "1" {
		t.Fatalf("Close logged %q, want exactly one bilan with lost=1 unconfirmed=1: the entry is counted once, by the bilan, and the frozen write is unconfirmed", lines)
	}
	if got := droppedWarnings(sink); got != 1 {
		t.Fatalf("dropped = %d, want 1: the entry admitted between closed and sealed is lost once", got)
	}
	writer.Open()
	awaitWarning(t, &writer.Out, "frozen\n")
	waitUntil(t, "the frozen write to settle", func() bool {
		return ask(sink, func() bool { return sink.inflight == nil })
	})
	if strings.Contains(writer.Out.String(), "QUEUEDMSG") {
		t.Fatalf("an entry counted as lost by the bilan reached the output: %q", writer.Out.String())
	}
	awaitSinkLog(t, sink)
	if lines := warntest.NotConfirmedLines(logs.String()); len(lines) != 1 {
		t.Fatalf("a second line appeared after the writer settled: %q, want the bilan alone", lines)
	}
}

func TestCloseSaysWhenAWriteIsStillRunningAtReturn(t *testing.T) {
	logs := warntest.CaptureDefaultLog(t)
	writer := warntest.NewGate("GATED")
	t.Cleanup(writer.Open)
	sink := newTestSink(t, writer, englishLostLine, slog.Default(), withIdleWait(time.Millisecond))
	_ = sink.Enqueue([]byte("GATED\n"))
	writer.AwaitWrite(t)
	sink.Close()
	awaitSinkLog(t, sink)
	if n := strings.Count(logs.String(), englishStillRunningLine()); n != 1 {
		t.Fatalf("Close returned with its last write still running and logged the note %d times, want once: %q", n, logs.String())
	}
}

func TestCloseSaysNothingWhenTheLastWriteIsJoined(t *testing.T) {
	logs := warntest.CaptureDefaultLog(t)
	var out warntest.Buffer
	sink := newTestSink(t, &out, englishLostLine, slog.Default())
	if _, err := sink.Write([]byte("done\n")); err != nil {
		t.Fatal(err)
	}
	sink.Close()
	awaitSinkLog(t, sink)
	if strings.Contains(logs.String(), englishStillRunningLine()) {
		t.Fatalf("Close logged that a write was still running although its last write was joined: %q", logs.String())
	}
}

func TestConcurrentSecondCloseReturnsOnlyAfterTheBilanIsLogged(t *testing.T) {
	holdBilan := make(chan struct{})
	bilanStarted := make(chan struct{})
	var startOnce sync.Once
	logs := warntest.CaptureDefaultLog(t, func(line string) {
		if strings.Contains(line, "not all confirmed") {
			startOnce.Do(func() { close(bilanStarted) })
			<-holdBilan
		}
	})
	writer := newFirstWriteRefused()
	t.Cleanup(writer.unblock)
	sink := newTestSink(t, writer, englishLostLine, slog.Default())
	_ = sink.Enqueue([]byte("INFLIGHT\n"))
	warntest.Await(t, writer.entered, "the warning was never handed to the writer")
	first := make(chan struct{})
	go func() {
		sink.Close()
		close(first)
	}()
	warntest.Await(t, bilanStarted, "the bilan never started logging")
	var bilanLoggedBeforeReturn atomic.Bool
	second := make(chan struct{})
	go func() {
		defer close(second)
		sink.Close()
		bilanLoggedBeforeReturn.Store(strings.Contains(logs.String(), "not all confirmed"))
	}()
	close(holdBilan)
	warntest.Await(t, second, "the second Close did not return")
	warntest.Await(t, first, "the first Close did not return")
	awaitSinkLog(t, sink)
	if !bilanLoggedBeforeReturn.Load() {
		t.Fatal("the second Close returned before the bilan was logged: it must wait for the first Close to finish")
	}
}

func TestWriterErrorDuringCloseIsAnnouncedOnce(t *testing.T) {
	logs := warntest.CaptureDefaultLog(t)
	writer := newFirstWriteRefused()
	t.Cleanup(writer.unblock)
	sink := newTestSink(t, writer, englishLostLine, slog.Default(), withIdleWait(asyncWaitGuard))
	if _, err := sink.Write([]byte("INFLIGHT\n")); !errors.Is(err, ErrLate) {
		t.Fatalf("write returned %v, want ErrLate", err)
	}
	warntest.Await(t, writer.entered, "the warning was never handed to the writer")
	if _, err := sink.Write(bytes.Repeat([]byte("x"), entryBytes+1)); !errors.Is(err, ErrAbandoned) {
		t.Fatalf("oversized write returned %v, want ErrAbandoned", err)
	}
	closed := warntest.Background(sink.Close)
	waitUntil(t, "Close to begin while the in-flight write is still blocked", func() bool { return isClosing(sink) })
	writer.unblock()
	warntest.Await(t, closed, "the background Close did not return")
	if !strings.Contains(writer.out.String(), englishLostLine(2)+"\n") {
		t.Fatalf("the failed write during Close was not followed by the summary of 2 lost warnings: output %q", writer.out.String())
	}
	awaitSinkLog(t, sink)
	if lines := warntest.NotConfirmedLines(logs.String()); len(lines) != 0 {
		t.Fatalf("closing logged %q, want no bilan: the summary was written before the sink sealed", lines)
	}
}

func TestSummaryFailingAfterCloseIsAnnouncedOnceAsADelta(t *testing.T) {
	logs := warntest.CaptureDefaultLog(t)
	writer := newFirstWriteRefused()
	t.Cleanup(writer.unblock)
	sink := newTestSink(t, writer, englishLostLine, slog.Default())
	if _, err := sink.Write(bytes.Repeat([]byte("x"), entryBytes+1)); !errors.Is(err, ErrAbandoned) {
		t.Fatalf("oversized write returned %v, want ErrAbandoned", err)
	}
	sink.Close()
	writer.unblock()
	waitUntil(t, "the summary refused after Close to be announced as a delta", func() bool {
		return len(warntest.NotConfirmedLines(logs.String())) == 2
	})
	awaitSinkLog(t, sink)
	lines := warntest.NotConfirmedLines(logs.String())
	if len(lines) != 2 || warntest.Field(lines[0], "lost") != "0" || warntest.Field(lines[0], "unconfirmed") != "1" || warntest.Field(lines[1], "lost") != "1" || warntest.Field(lines[1], "unconfirmed") != "0" {
		t.Fatalf("Close logged %q, want the bilan (lost=0 unconfirmed=1) then one delta (lost=1 unconfirmed=0): the bilan names the refused summary as unconfirmed, and its loss is announced once when the summary fails", lines)
	}
}

func TestRefusedSummaryBeforeCloseIsNotLoggedUntilClose(t *testing.T) {
	logs := warntest.CaptureDefaultLog(t)
	writer := newSummaryRefusingWriter(false)
	sink := newTestSink(t, writer, englishLostLine, slog.Default(), withIdleWait(asyncWaitGuard))
	if _, err := sink.Write(bytes.Repeat([]byte("x"), entryBytes+1)); !errors.Is(err, ErrAbandoned) {
		t.Fatalf("oversized write returned %v, want ErrAbandoned", err)
	}
	awaitQueued(t, sink.Enqueue([]byte("first\n")))
	awaitSinkLog(t, sink)
	if logs.String() != "" {
		t.Fatalf("a summary refused before Close was logged %q, want nothing: the refusal is not final until Close", logs.String())
	}
	sink.Close()
	waitUntil(t, "the summary to end the output", func() bool { return strings.HasSuffix(writer.out.String(), englishLostLine(1)+"\n") })
	awaitSinkLog(t, sink)
	if logs.String() != "" {
		t.Fatalf("Close logged %q although its summary was written, want nothing", logs.String())
	}
}

func TestSummaryRefusedAtCloseIsAnnouncedOnceByTheBilan(t *testing.T) {
	logs := warntest.CaptureDefaultLog(t)
	writer := newSummaryRefusingWriter(true)
	sink := newTestSink(t, writer, englishLostLine, slog.Default())
	if _, err := sink.Write(bytes.Repeat([]byte("x"), entryBytes+1)); !errors.Is(err, ErrAbandoned) {
		t.Fatalf("oversized write returned %v, want ErrAbandoned", err)
	}
	sink.Close()
	awaitSinkLog(t, sink)
	lines := warntest.NotConfirmedLines(logs.String())
	if len(lines) != 1 || warntest.Field(lines[0], "lost") != "1" || warntest.Field(lines[0], "unconfirmed") != "0" {
		t.Fatalf("Close logged %q, want exactly one line with lost=1 unconfirmed=0: the summary was definitively refused at Close, so the bilan is the one announcement", lines)
	}
}

func TestSecondCloseIsSilentAndRecountsNothing(t *testing.T) {
	logger, logs := warntest.NewLogger(nil)
	writer := warntest.NewGate("frozen")
	t.Cleanup(writer.Open)
	sink := newTestSink(t, writer, englishLostLine, logger)
	if _, err := sink.Write([]byte("frozen\n")); !errors.Is(err, ErrLate) {
		t.Fatalf("write returned %v, want ErrLate", err)
	}
	if _, err := sink.Write([]byte("QUEUED\n")); !errors.Is(err, ErrLate) {
		t.Fatalf("write returned %v, want ErrLate", err)
	}
	sink.Close()
	droppedAfterFirst := droppedWarnings(sink)
	awaitSinkLog(t, sink)
	logsAfterFirst := strings.Count(logs.String(), "not all confirmed")
	if logsAfterFirst != 1 {
		t.Fatalf("the first Close logged %d unconfirmed lines, want 1", logsAfterFirst)
	}

	sink.Close()
	if got := droppedWarnings(sink); got != droppedAfterFirst {
		t.Fatalf("a second Close changed dropped from %d to %d, want no recount", droppedAfterFirst, got)
	}
	awaitSinkLog(t, sink)
	if got := strings.Count(logs.String(), "not all confirmed"); got != logsAfterFirst {
		t.Fatalf("a second Close logged %d more lines, want none", got-logsAfterFirst)
	}
}

func TestWarningAfterCloseIsAnnouncedOnlyWithItsNewLoss(t *testing.T) {
	logs := warntest.CaptureDefaultLog(t)
	writer := warntest.NewGate("frozen")
	t.Cleanup(writer.Open)
	sink := newTestSink(t, writer, englishLostLine, slog.Default())
	if _, err := sink.Write([]byte("frozen\n")); !errors.Is(err, ErrLate) {
		t.Fatalf("write returned %v, want ErrLate", err)
	}
	sink.Close()
	awaitLogIdle(t, &sink.log)
	before := strings.Count(logs.String(), "not all confirmed")

	if err := sink.Announce("OVERRUN"); !errors.Is(err, ErrAbandoned) {
		t.Fatalf("the overrun behind a frozen writer after Close returned %v, want ErrAbandoned", err)
	}
	awaitLogIdle(t, &sink.log)
	if got := strings.Count(logs.String(), "not all confirmed"); got != before+1 {
		t.Fatalf("the lost overrun after Close logged %d new lines, want 1", got-before)
	}
	awaitSinkLog(t, sink)
	line := lastNotConfirmed(logs.String())
	if warntest.Field(line, "lost") != "1" || warntest.Field(line, "unconfirmed") != "0" {
		t.Fatalf("the lost overrun after Close logged %q, want lost=1 and unconfirmed=0: the bilan already announced the frozen write as unconfirmed", line)
	}
	if !strings.HasSuffix(line, `msg="warnings were not all confirmed when the sink closed" lost=1 unconfirmed=0`) {
		t.Fatalf("the lost overrun after Close logged %q, want the exact summary line with lost=1 unconfirmed=0", line)
	}
}

func TestLateSuccessAfterAnUnconfirmedWriteIsWrittenOnceAndNotCounted(t *testing.T) {
	writer := warntest.NewGate("LATE")
	t.Cleanup(writer.Open)
	sink := newTestSink(t, writer, englishLostLine, discardLogger())
	if _, err := sink.Write([]byte("LATE\n")); !errors.Is(err, ErrLate) {
		t.Fatalf("a late write behind a frozen writer returned %v, want ErrLate", err)
	}
	if got := unconfirmedCount(sink); got != 1 {
		t.Fatalf("unconfirmed = %d while the writer is frozen, want 1", got)
	}

	writer.Open()
	waitUntil(t, "the late write to settle", func() bool { return unconfirmedCount(sink) == 0 })
	if got := strings.Count(writer.Out.String(), "LATE\n"); got != 1 {
		t.Fatalf("the late warning was written %d times, want once: %q", got, writer.Out.String())
	}
	if got := droppedWarnings(sink); got != 0 {
		t.Fatalf("dropped = %d after a late success, want 0: a confirmed write is not lost", got)
	}
}

func TestQueuedBehindAStalledWriterIsLateAndLostAtClose(t *testing.T) {
	writer := warntest.NewGate("frozen")
	t.Cleanup(writer.Open)
	sink := newTestSink(t, writer, englishLostLine, discardLogger())
	frozen := warntest.Background(func() {
		if _, err := sink.Write([]byte("frozen\n")); !errors.Is(err, ErrLate) {
			t.Errorf("write returned %v, want ErrLate", err)
		}
	})
	writer.AwaitWrite(t)

	var n int
	var err error
	queued := warntest.Background(func() { n, err = sink.Write([]byte("QUEUEDMSG\n")) })
	waitUntil(t, "the queued warning to wait behind the frozen writer", func() bool { return queuedWarnings(sink) == 1 })
	warntest.Await(t, queued, "the queued write did not return once its budget expired")
	if !errors.Is(err, ErrLate) || n != 0 {
		t.Fatalf("the queued warning behind the frozen writer returned (%d, %v), want (0, ErrLate)", n, err)
	}
	sink.Close()
	if got := droppedWarnings(sink); got != 1 {
		t.Fatalf("dropped = %d at Close, want 1: the queued warning was never handed to the writer", got)
	}
	warntest.Await(t, frozen, "the frozen write did not return")
	writer.Open()
	awaitSinkQuiet(t, sink)
	if strings.Contains(writer.Out.String(), "QUEUEDMSG") {
		t.Fatalf("a warning reported as abandoned reached the output: %q", writer.Out.String())
	}
}

func TestQueuedWarningUnconfirmedAtBudgetReturnsLateWithoutCount(t *testing.T) {
	writer := warntest.NewGate("frozen")
	t.Cleanup(writer.Open)
	sink := newTestSink(t, writer, englishLostLine, discardLogger())
	frozen := warntest.Background(func() {
		if _, err := sink.Write([]byte("frozen\n")); !errors.Is(err, ErrLate) {
			t.Errorf("write returned %v, want ErrLate", err)
		}
	})
	writer.AwaitWrite(t)

	n, err := sink.Write([]byte("QUEUEDMSG\n"))
	if !errors.Is(err, ErrLate) || n != 0 {
		t.Fatalf("a queued warning unconfirmed at the budget returned (%d, %v), want (0, ErrLate)", n, err)
	}
	if got := droppedWarnings(sink); got != 0 {
		t.Fatalf("dropped = %d for an unconfirmed warning, want 0", got)
	}
	warntest.Await(t, frozen, "the frozen write did not return")
	writer.Open()
}

func TestAdmissionAfterTheBilanStartsNoWriteAndCountsItsLoss(t *testing.T) {
	logger, logs := warntest.NewLogger(nil)
	var out warntest.Buffer
	sink := newTestSink(t, &out, englishLostLine, logger)
	if _, err := sink.Write([]byte("before\n")); err != nil {
		t.Fatal(err)
	}
	sink.Close()
	lastBefore := ask(sink, func() chan struct{} { return sink.lastLogged })

	if _, err := sink.Write([]byte("after\n")); !errors.Is(err, ErrAbandoned) {
		t.Fatalf("a write admitted after the bilan returned %v, want ErrAbandoned", err)
	}
	if busy := ask(sink, func() bool { return sink.inflight != nil }); busy {
		t.Fatal("a write admitted after the bilan started an I/O goroutine")
	}
	if lastAfter := ask(sink, func() chan struct{} { return sink.lastLogged }); lastAfter != lastBefore {
		t.Fatal("a write refused after the bilan replaced the last write that Close joins")
	}
	if out.String() != "before\n" {
		t.Fatalf("output = %q, want only the write before Close", out.String())
	}
	awaitSinkLog(t, sink)
	if n := strings.Count(logs.String(), "not all confirmed"); n != 1 {
		t.Fatalf("logged %d unconfirmed lines for the refused admission, want 1: %q", n, logs.String())
	}
	awaitSinkLog(t, sink)
	line := lastNotConfirmed(logs.String())
	if warntest.Field(line, "lost") != "1" || warntest.Field(line, "unconfirmed") != "0" {
		t.Fatalf("the refused admission logged %q, want lost=1 and unconfirmed=0", line)
	}
}

func TestCloseJoinsTheWriteLaunchedLast(t *testing.T) {
	warnings := warntest.NewGate("GATED")
	t.Cleanup(warnings.Open)
	sink := newTestSink(t, warnings, englishLostLine, discardLogger())
	if _, err := sink.Write([]byte("first\n")); err != nil {
		t.Fatal(err)
	}
	firstLogged := ask(sink, func() chan struct{} { return sink.lastLogged })
	warntest.Await(t, firstLogged, "the first write never finished logging")

	sink.Enqueue([]byte("GATED\n"))
	warnings.AwaitWrite(t)
	gatedLogged := ask(sink, func() chan struct{} { return sink.lastLogged })
	if gatedLogged == firstLogged {
		t.Fatal("the write launched last is not the one Close joins: lastLogged still names the first write")
	}
	select {
	case <-gatedLogged:
		t.Fatal("the write launched last is already logged while its writer is still blocked")
	default:
	}
	warnings.Open()
	warntest.Await(t, gatedLogged, "the gated write never finished logging")
}

func TestCloseReturnsOnlyAfterTheLastLaunchedWriteIsOnOutput(t *testing.T) {
	warnings := warntest.NewGate("LAST")
	t.Cleanup(warnings.Open)
	sink := newTestSink(t, warnings, englishLostLine, discardLogger(), withIdleWait(time.Nanosecond))
	_ = sink.Enqueue([]byte("LAST\n"))
	warnings.AwaitWrite(t)
	closed := make(chan struct{})
	go func() {
		defer close(closed)
		sink.Close()
	}()
	waitUntil(t, "Close to wait on the last write", func() bool { return isClosing(sink) })
	warnings.Open()
	warntest.Await(t, closed, "Close did not return once the last write finished")
	if !strings.Contains(warnings.Out.String(), "LAST\n") {
		t.Fatalf("Close returned before the write launched last reached the output: %q", warnings.Out.String())
	}
}
