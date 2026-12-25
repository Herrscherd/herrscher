package host

import (
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/warntest"
)

func TestNoticeEmittedBeforeBindReachesTheSocketOnBind(t *testing.T) {
	notices := &sessionNotices{}
	notices.Announce(testSession, contracts.Notice{Code: contracts.CodeAccountFallback})

	recorder := &socketRecorder{}
	notices.bind(recorder.record)

	assertNoticeOnSocket(t, recorder, contracts.CodeAccountFallback)
}

func TestNoticesEmittedWhileBindingAreDeliveredOnce(t *testing.T) {
	const emitters = 64
	notices := &sessionNotices{}
	delivered := 0
	start := make(chan struct{})
	var emitting sync.WaitGroup
	for range emitters {
		emitting.Go(func() {
			<-start
			notices.Announce(testSession, contracts.Notice{Code: contracts.CodeAccountFallback})
		})
	}
	close(start)
	notices.bind(func(string, contracts.Event) { delivered++ })
	emitting.Wait()

	if delivered != emitters {
		t.Fatalf("delivered %d notices, want %d", delivered, emitters)
	}
}

func TestNoticesHeldBeforeBindReplayInEmissionOrder(t *testing.T) {
	codes := []contracts.Code{contracts.CodeAccountFallback, contracts.CodeConnectorReconnect, contracts.CodeSessionPRMerged}
	notices := &sessionNotices{}
	for _, code := range codes {
		notices.Announce(testSession, contracts.Notice{Code: code})
	}

	recorder := &socketRecorder{}
	notices.bind(recorder.record)

	var replayed []contracts.Code
	for _, published := range recorder.events {
		replayed = append(replayed, published.event.Notice.Code)
	}
	if !slices.Equal(replayed, codes) {
		t.Fatalf("replayed %v, want the emission order %v", replayed, codes)
	}
}

func captureLogs(t *testing.T) *warntest.Buffer {
	t.Helper()
	logs := &warntest.Buffer{}
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	return logs
}

func TestNoticesHeldBeyondTheLimitAreCountedAndReportedOnceAtBind(t *testing.T) {
	const extra = 3
	logs := captureLogs(t)

	notices := &sessionNotices{}
	for range pendingNoticeLimit + extra {
		notices.Announce(testSession, contracts.Notice{Code: contracts.CodeAccountFallback})
	}
	recorder := &socketRecorder{}
	notices.bind(recorder.record)

	if got := len(recorder.events); got != pendingNoticeLimit {
		t.Fatalf("delivered %d notices on bind, want the %d held", got, pendingNoticeLimit)
	}
	if out := logs.String(); strings.Count(out, "\n") != 1 || !strings.Contains(out, "lost=3") {
		t.Fatalf("log = %q, want exactly one line reporting lost=%d", out, extra)
	}
}
