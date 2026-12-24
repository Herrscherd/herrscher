package host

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
)

func englishLostLine(messages *clitext.Messages) func(lost int) string {
	return func(lost int) string {
		return messages.For(i18n.English).Text(clitext.WarnWarningsDropped, map[string]any{clitext.ParamCount: lost})
	}
}

func englishStillRunningLine(messages *clitext.Messages) string {
	return messages.For(i18n.English).Text(clitext.WarnWriteStillRunning, nil)
}

func discardLogger() *slog.Logger {
	return slog.New(slog.DiscardHandler)
}

func newTestWarningSink(t *testing.T, messages *clitext.Messages, out io.Writer, lostLine func(lost int) string, logger *slog.Logger, opts ...sinkOption) *warningSink {
	t.Helper()
	sink := newWarningSink(messages, out, lostLine, logger, opts...)
	t.Cleanup(func() {
		if gated, ok := out.(*gatedWarnings); ok {
			gated.open()
		}
		sink.Close()
	})
	return sink
}

func testHub(t *testing.T, h *hub) *hub {
	t.Helper()
	return testHubLogged(t, h, discardLogger())
}

func testHubLogged(t *testing.T, h *hub, logger *slog.Logger) *hub {
	t.Helper()
	if h.sessions == nil {
		h.sessions = newSessionTable(h.messages, nil, nil)
	}
	h.bindSessionState()
	if h.accessAsked == nil {
		h.accessAsked = func(string) bool { return false }
	}
	if h.warnBudget == 0 {
		h.warnBudget = warningWriteBudget
	}
	out := h.warnings
	if out == nil {
		out = io.Discard
	}
	h.sink = newWarningSink(h.messages, out, englishLostLine(h.messages), logger, withWriteBudget(h.warnBudget))
	h.warnings = h.sink
	t.Cleanup(func() { closeHubSink(t, h) })
	t.Cleanup(h.stopLive)
	return h
}

func closeHubSink(t *testing.T, h *hub) {
	t.Helper()
	if h.sink != nil {
		h.sink.Close()
		awaitSinkLog(t, h.sink)
	}
}

func droppedWarnings(s *warningSink) int {
	return ask(s, func() int { return s.dropped })
}

func queuedWarnings(s *warningSink) int {
	return ask(s, func() int { return len(s.queue) })
}

func stallOnBlockedLine(t *testing.T, sink *warningSink, writer *gatedWarnings) {
	t.Helper()
	confirm := sink.Enqueue([]byte("blocked\n"))
	awaitGatedWrite(t, writer)
	spent := make(chan struct{})
	close(spent)
	if err := confirm(spent); !errors.Is(err, errWarningLate) {
		t.Fatalf("write returned %v, want errWarningLate", err)
	}
}

func fillQueueBehindBlockedWrite(t *testing.T, sink *warningSink) {
	t.Helper()
	for i := range warningQueueLimit {
		if _, err := sink.Write([]byte("item " + strconv.Itoa(i) + "\n")); !errors.Is(err, errWarningLate) {
			t.Fatalf("write returned %v, want errWarningLate", err)
		}
	}
}

func writeOverflow(t *testing.T, sink *warningSink, count int) {
	t.Helper()
	for range count {
		if _, err := sink.Write([]byte("overflow\n")); !errors.Is(err, errWarningAbandoned) {
			t.Fatalf("write returned %v, want errWarningAbandoned", err)
		}
	}
}

type summaryRefusingWriter struct {
	out     lockedBuffer
	refused bool
	always  bool
	written chan struct{}
}

func newSummaryRefusingWriter(always bool) *summaryRefusingWriter {
	return &summaryRefusingWriter{always: always, written: make(chan struct{}, 1)}
}

func (w *summaryRefusingWriter) Write(p []byte) (int, error) {
	if (w.always || !w.refused) && strings.Contains(string(p), "lost") {
		w.refused = true
		return 0, errors.New("the summary was refused")
	}
	n, err := w.out.Write(p)
	select {
	case w.written <- struct{}{}:
	default:
	}
	return n, err
}

func unconfirmedLine(text string) string {
	for _, line := range strings.Split(text, "\n") {
		if strings.Contains(line, "not all confirmed") {
			return line
		}
	}
	return ""
}

func unconfirmedAtClose(t *testing.T, logs string) int {
	t.Helper()
	line := unconfirmedLine(logs)
	_, value, found := strings.Cut(line, "unconfirmed=")
	if !found {
		return 0
	}
	count, err := strconv.Atoi(strings.Fields(value)[0])
	if err != nil {
		t.Fatalf("the unconfirmed count in %q is not a number: %v", line, err)
	}
	return count
}

func isWarningOutcome(err error) bool {
	return err == nil || errors.Is(err, errWarningLate) || errors.Is(err, errWarningAbandoned)
}

func unconfirmedCount(s *warningSink) int {
	return ask(s, func() int {
		if s.inflight != nil {
			return 1
		}
		return 0
	})
}

func waitUntil(t *testing.T, what string, condition func() bool) {
	t.Helper()
	if !holdsWithin(t, pollEvery(t, time.Millisecond), asyncWaitGuard, condition) {
		t.Fatalf("timed out waiting for %s", what)
	}
}

func lastUnconfirmedLine(text string) string {
	last := ""
	for _, line := range strings.Split(text, "\n") {
		if strings.Contains(line, "not all confirmed") {
			last = line
		}
	}
	return last
}

type refusingEntryWriter struct {
	marker string
	out    lockedBuffer
}

var errEntryRefused = errors.New("the writer refused the entry")

func (w *refusingEntryWriter) Write(p []byte) (int, error) {
	if strings.Contains(string(p), w.marker) {
		return 0, errEntryRefused
	}
	return w.out.Write(p)
}

func expiresAfter(d time.Duration) <-chan struct{} {
	expired := make(chan struct{})
	time.AfterFunc(d, func() { close(expired) })
	return expired
}

func awaitBackground(t *testing.T, done <-chan struct{}, failure string) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal(failure)
	}
}

type firstWriteRefused struct {
	entered  chan struct{}
	release  chan struct{}
	started  atomic.Bool
	out      lockedBuffer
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

func isClosing(s *warningSink) bool {
	return ask(s, func() bool { return s.closed })
}

func notConfirmedLines(text string) []string {
	var lines []string
	for _, line := range strings.Split(text, "\n") {
		if strings.Contains(line, "not all confirmed") {
			lines = append(lines, line)
		}
	}
	return lines
}

func warnLinesOutsideBilan(messages *clitext.Messages, text string) []string {
	var lines []string
	for _, line := range strings.Split(text, "\n") {
		if strings.Contains(line, "level=WARN") && !strings.Contains(line, "not all confirmed") && !strings.Contains(line, englishStillRunningLine(messages)) {
			lines = append(lines, line)
		}
	}
	return lines
}

type hookedLog struct {
	buf  lockedBuffer
	hook func(line string)
}

func (h *hookedLog) Write(p []byte) (int, error) {
	if h.hook != nil {
		h.hook(string(p))
	}
	return h.buf.Write(p)
}

func (h *hookedLog) String() string {
	return h.buf.String()
}

func captureDefaultLog(t *testing.T, hook ...func(line string)) *hookedLog {
	t.Helper()
	var lineHook func(line string)
	if len(hook) > 0 {
		lineHook = hook[0]
	}
	logger, logs := newCapturedLogger(lineHook)
	previous := slog.Default()
	slog.SetDefault(logger)
	t.Cleanup(func() { slog.SetDefault(previous) })
	return logs
}

func newCapturedLogger(hook func(line string)) (*slog.Logger, *hookedLog) {
	logs := &hookedLog{hook: hook}
	return slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelInfo})), logs
}

func logField(line, key string) string {
	for _, field := range strings.Fields(line) {
		if value, found := strings.CutPrefix(field, key+"="); found {
			return value
		}
	}
	return ""
}
