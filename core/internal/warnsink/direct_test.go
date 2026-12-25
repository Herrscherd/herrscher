package warnsink

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/testsupport/warntest"
)

func TestSinkSerializesDrainAndDirectWritesOnABareBuffer(t *testing.T) {
	const writes = 300
	var out bytes.Buffer
	sink := newTestSink(t, &out, englishLostLine, discardLogger())
	direct := warntest.Background(func() {
		for range writes {
			if err := sink.Announce("direct"); err != nil {
				t.Error(err)
			}
		}
	})
	for range writes {
		if _, err := sink.Write([]byte("queued\n")); !isWarningOutcome(err) {
			t.Error(err)
		}
	}
	<-direct
	window := within(10 * time.Second)
	if !sink.Flush(window) {
		t.Fatal("the sink did not drain")
	}
	if got := strings.Count(out.String(), "direct\n"); got != writes {
		t.Fatalf("%d direct writes reached the output, want %d", got, writes)
	}
}

func TestOverrunWaitsForAPendingDirectWriteInsteadOfBeingRefused(t *testing.T) {
	writer := warntest.NewGate("late")
	t.Cleanup(writer.Open)
	sink := newTestSink(t, writer, englishLostLine, discardLogger())
	_ = sink.Enqueue([]byte("late\n"))
	writer.AwaitWrite(t)

	time.AfterFunc(50*time.Millisecond, writer.Open)
	if err := sink.Announce("overrun"); err != nil {
		t.Fatalf("the overrun was refused behind a direct write that was then released: %v", err)
	}
	if !strings.Contains(writer.Out.String(), "overrun\n") {
		t.Fatalf("the overrun did not reach the output: %q", writer.Out.String())
	}
	if _, err := sink.Write([]byte("after\n")); err != nil {
		t.Fatalf("a write after the release returned %v, want nil", err)
	}
	if !strings.Contains(writer.Out.String(), "after\n") {
		t.Fatalf("the write after the release did not reach the output: %q", writer.Out.String())
	}
}

func TestOverrunIsCountedWhenTheWriterStaysFrozenForTheWholeBudget(t *testing.T) {
	writer := warntest.NewGate("late")
	t.Cleanup(writer.Open)
	sink := newTestSink(t, writer, englishLostLine, discardLogger())
	if _, err := sink.Write([]byte("late\n")); !errors.Is(err, ErrLate) {
		t.Fatalf("a late write behind a frozen writer returned %v, want ErrLate", err)
	}
	before := droppedWarnings(sink)
	if err := sink.Announce("overrun"); !errors.Is(err, ErrAbandoned) {
		t.Fatalf("an overrun behind a frozen writer returned %v, want ErrAbandoned", err)
	}
	if got := droppedWarnings(sink); got != before+1 {
		t.Fatalf("dropped count went from %d to %d, want the lost overrun counted", before, got)
	}
	writer.Open()
	awaitWarning(t, &writer.Out, "late\n")
	awaitSinkQuiet(t, sink)
	if strings.Contains(writer.Out.String(), "overrun") {
		t.Fatalf("an overrun counted as lost reached the output after the writer unblocked: %q", writer.Out.String())
	}
}

func TestAbandonedOverrunIsSilentUntilTheBilan(t *testing.T) {
	logger, logs := warntest.NewLogger(nil)
	writer := warntest.NewGate("slow")
	t.Cleanup(writer.Open)
	sink := newTestSink(t, writer, englishLostLine, logger)
	_ = sink.Enqueue([]byte("slow\n"))
	writer.AwaitWrite(t)
	if err := sink.Announce("overrun"); !errors.Is(err, ErrAbandoned) {
		t.Fatalf("an overrun behind a slow write returned %v, want ErrAbandoned", err)
	}
	awaitSinkLog(t, sink)
	if logs.String() != "" {
		t.Fatalf("an abandoned overrun logged %q before Close: only the bilan announces it", logs.String())
	}
}

func TestDirectWriteBehindAStalledSinkNeverWaitsAndIsLostNeverWritten(t *testing.T) {
	writer := warntest.NewGate("frozen")
	t.Cleanup(writer.Open)
	sink := newTestSink(t, writer, englishLostLine, discardLogger())
	if _, err := sink.Write([]byte("frozen\n")); !errors.Is(err, ErrLate) {
		t.Fatalf("write returned %v, want ErrLate", err)
	}
	writer.AwaitWrite(t)

	started := time.Now()
	if err := sink.Announce("FIRST"); !errors.Is(err, ErrAbandoned) {
		t.Fatalf("the first announce behind a stalled sink returned %v, want ErrAbandoned", err)
	}
	if err := sink.Announce("SECOND"); !errors.Is(err, ErrAbandoned) {
		t.Fatalf("the second announce behind a stalled sink returned %v, want ErrAbandoned", err)
	}
	if elapsed := time.Since(started); elapsed > sink.budget/2 {
		t.Fatalf("two announces behind a stalled sink held %v, want under %v", elapsed.Round(time.Millisecond), sink.budget/2)
	}
	if got := droppedWarnings(sink); got != 2 {
		t.Fatalf("dropped %d warnings, want 2: both announces never obtained the writer", got)
	}
	writer.Open()
	awaitWarning(t, &writer.Out, "frozen\n")
	awaitSinkQuiet(t, sink)
	if out := writer.Out.String(); strings.Contains(out, "FIRST") || strings.Contains(out, "SECOND") {
		t.Fatalf("an announce counted as lost reached the output: %q", out)
	}
}
