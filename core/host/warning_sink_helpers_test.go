package host

import (
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval/consent"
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

func adjusted(needs hubNeeds, adjustments []func(*hubNeeds)) hubNeeds {
	for _, adjust := range adjustments {
		adjust(&needs)
	}
	return needs
}

func askingThrough(asked *consent.Broker) func(*hubNeeds) {
	return func(needs *hubNeeds) { needs.asked = asked }
}

func testHub(t *testing.T, needs hubNeeds) *hub {
	t.Helper()
	return testHubLogged(t, needs, discardLogger())
}

func testHubLogged(t *testing.T, needs hubNeeds, logger *slog.Logger) *hub {
	t.Helper()
	if needs.sessions == nil {
		needs.sessions = idleTable()
	}
	if needs.warnings == nil {
		needs.warnings = io.Discard
	}
	if needs.bridges == nil {
		needs.bridges = &stubBridges{}
	}
	if needs.runtime == (RuntimeLayout{}) {
		needs.runtime = isolatedRuntimeDir(t)
	}
	needs.log = logger
	created := newHub(needs)
	t.Cleanup(func() { closeHubSink(t, created) })
	t.Cleanup(created.presence.StopLive)
	return created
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
