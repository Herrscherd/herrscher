package warnsink

import (
	"errors"
	"io"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/warntest"
)

const asyncWaitGuard = 30 * time.Second

func lostLineIn(lang i18n.Language) func(lost int) string {
	return func(lost int) string {
		return clitext.NewMessages().For(lang).Text(clitext.WarnWarningsDropped, clitext.Params{clitext.ParamCount: lost})
	}
}

func englishLostLine(lost int) string {
	return lostLineIn(i18n.English)(lost)
}

func englishStillRunningLine() string {
	return clitext.NewMessages().For(i18n.English).Text(clitext.WarnWriteStillRunning, nil)
}

func discardLogger() *slog.Logger {
	return slog.New(slog.DiscardHandler)
}

func withIdleWait(wait time.Duration) func(*Sink) {
	return func(s *Sink) { s.idleWait = wait }
}

func withWriteBudget(budget time.Duration) func(*Sink) {
	return func(s *Sink) { s.budget, s.idleWait = budget, budget }
}

func newTestSink(t *testing.T, out io.Writer, lostLine func(lost int) string, logger *slog.Logger, opts ...func(*Sink)) *Sink {
	t.Helper()
	sink := New(out, Lines{Lost: lostLine, StillRunning: englishStillRunningLine}, logger, WriteBudget)
	for _, opt := range opts {
		opt(sink)
	}
	t.Cleanup(func() {
		if gate, ok := out.(*warntest.Gate); ok {
			gate.Open()
		}
		sink.Close()
	})
	return sink
}

func within(limit time.Duration) func(done <-chan struct{}) bool {
	return func(done <-chan struct{}) bool { return waitWithin(done, limit) }
}

func waitUntil(t *testing.T, what string, condition func() bool) {
	t.Helper()
	expired := expiresAfter(asyncWaitGuard)
	ticker := time.NewTicker(time.Millisecond)
	defer ticker.Stop()
	for !condition() {
		select {
		case <-ticker.C:
		case <-expired:
			t.Fatalf("timed out waiting for %s", what)
		}
	}
}

func awaitWarning(t *testing.T, warnings *warntest.Buffer, want string) {
	t.Helper()
	waitUntil(t, "a warning that mentions "+want, func() bool { return strings.Contains(warnings.String(), want) })
}

func expiresAfter(d time.Duration) <-chan struct{} {
	expired := make(chan struct{})
	time.AfterFunc(d, func() { close(expired) })
	return expired
}

func gateUntilCleanup(t *testing.T) (chan struct{}, func()) {
	t.Helper()
	gate := make(chan struct{})
	var once sync.Once
	open := func() { once.Do(func() { close(gate) }) }
	t.Cleanup(open)
	return gate, open
}

func awaitLogIdle(t *testing.T, log *boundedLog) {
	t.Helper()
	if !log.drain(expiresAfter(5 * time.Second)) {
		t.Fatal("the log did not write its pending lines within 5 s")
	}
}

func awaitSinkLog(t *testing.T, sink *Sink) {
	t.Helper()
	awaitLogIdle(t, &sink.log)
}

func awaitSinkQuiet(t *testing.T, sink *Sink) {
	t.Helper()
	waitUntil(t, "the warning sink to finish its last write", func() bool {
		return ask(sink, func() bool { return sink.inflight == nil && len(sink.queue) == 0 })
	})
}

func droppedWarnings(s *Sink) int {
	return ask(s, func() int { return s.dropped })
}

func queuedWarnings(s *Sink) int {
	return ask(s, func() int { return len(s.queue) })
}

func unconfirmedCount(s *Sink) int {
	return ask(s, func() int {
		if s.inflight != nil {
			return 1
		}
		return 0
	})
}

func isClosing(s *Sink) bool {
	return ask(s, func() bool { return s.closed })
}

func isWarningOutcome(err error) bool {
	return err == nil || errors.Is(err, ErrLate) || errors.Is(err, ErrAbandoned)
}

func firstNotConfirmed(text string) string {
	lines := warntest.NotConfirmedLines(text)
	if len(lines) == 0 {
		return ""
	}
	return lines[0]
}

func lastNotConfirmed(text string) string {
	lines := warntest.NotConfirmedLines(text)
	if len(lines) == 0 {
		return ""
	}
	return lines[len(lines)-1]
}

func unconfirmedAtClose(t *testing.T, logs string) int {
	t.Helper()
	line := firstNotConfirmed(logs)
	if line == "" {
		return 0
	}
	count, err := strconv.Atoi(warntest.Field(line, "unconfirmed"))
	if err != nil {
		t.Fatalf("the unconfirmed count in %q is not a number: %v", line, err)
	}
	return count
}

func stallOnBlockedLine(t *testing.T, sink *Sink, writer *warntest.Gate) {
	t.Helper()
	confirm := sink.Enqueue([]byte("blocked\n"))
	writer.AwaitWrite(t)
	spent := make(chan struct{})
	close(spent)
	if err := confirm(spent); !errors.Is(err, ErrLate) {
		t.Fatalf("write returned %v, want ErrLate", err)
	}
}

func fillQueueBehindBlockedWrite(t *testing.T, sink *Sink) {
	t.Helper()
	for i := range queueLimit {
		if _, err := sink.Write([]byte("item " + strconv.Itoa(i) + "\n")); !errors.Is(err, ErrLate) {
			t.Fatalf("write returned %v, want ErrLate", err)
		}
	}
}

func writeOverflow(t *testing.T, sink *Sink, count int) {
	t.Helper()
	for range count {
		if _, err := sink.Write([]byte("overflow\n")); !errors.Is(err, ErrAbandoned) {
			t.Fatalf("write returned %v, want ErrAbandoned", err)
		}
	}
}

type summaryRefusingWriter struct {
	out     warntest.Buffer
	refused bool
	always  bool
}

func newSummaryRefusingWriter(always bool) *summaryRefusingWriter {
	return &summaryRefusingWriter{always: always}
}

func (w *summaryRefusingWriter) Write(p []byte) (int, error) {
	if (w.always || !w.refused) && strings.Contains(string(p), "lost") {
		w.refused = true
		return 0, errors.New("the summary was refused")
	}
	return w.out.Write(p)
}

type refusingEntryWriter struct {
	marker string
	out    warntest.Buffer
}

var errEntryRefused = errors.New("the writer refused the entry")

func (w *refusingEntryWriter) Write(p []byte) (int, error) {
	if strings.Contains(string(p), w.marker) {
		return 0, errEntryRefused
	}
	return w.out.Write(p)
}

type firstWriteRefused struct {
	entered  chan struct{}
	release  chan struct{}
	started  atomic.Bool
	out      warntest.Buffer
	openOnce sync.Once
}

func newFirstWriteRefused() *firstWriteRefused {
	return &firstWriteRefused{entered: make(chan struct{}), release: make(chan struct{})}
}

func (w *firstWriteRefused) Write(p []byte) (int, error) {
	if !w.started.Swap(true) {
		close(w.entered)
		<-w.release
		return 0, errEntryRefused
	}
	return w.out.Write(p)
}

func (w *firstWriteRefused) unblock() {
	w.openOnce.Do(func() { close(w.release) })
}
