package host

import (
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/sessiongit"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/warntest"
	"github.com/Herrscherd/herrscher/core/internal/warnsink"
)

const asyncWaitGuard = 30 * time.Second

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
	if h.turnPushes == nil {
		h.turnPushes = sessiongit.NewTurnPushes(sessionCheckouts{store: h.st}, sessionRemoteLimit, logger)
	}
	if h.warnBudget == 0 {
		h.warnBudget = warnsink.WriteBudget
	}
	out := h.warnings
	if out == nil {
		out = io.Discard
	}
	h.sink = warnsink.New(out, warnsink.Lines{Lost: englishLostLine(h.messages), StillRunning: func() string { return englishStillRunningLine(h.messages) }}, logger, h.warnBudget)
	h.warnings = h.sink
	t.Cleanup(func() { closeHubSink(t, h) })
	t.Cleanup(h.stopLive)
	return h
}

func closeHubSink(t *testing.T, h *hub) {
	t.Helper()
	if h.sink != nil {
		h.sink.Close()
	}
}

func waitUntil(t *testing.T, what string, condition func() bool) {
	t.Helper()
	if !holdsWithin(t, pollEvery(t, time.Millisecond), asyncWaitGuard, condition) {
		t.Fatalf("timed out waiting for %s", what)
	}
}

func awaitSinkQuiet(t *testing.T, sink *warnsink.Sink) {
	t.Helper()
	waitUntil(t, "the warning sink to finish its last write", func() bool {
		return sink.Flush(func(done <-chan struct{}) bool {
			select {
			case <-done:
				return true
			case <-time.After(asyncWaitGuard):
				return false
			}
		})
	})
}

func awaitLogged(t *testing.T, logs *warntest.Log, want string) {
	t.Helper()
	waitUntil(t, "the log to hold "+want, func() bool { return strings.Contains(logs.String(), want) })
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
