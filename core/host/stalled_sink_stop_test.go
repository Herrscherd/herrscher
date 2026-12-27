package host

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/turn"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/warntest"
	"github.com/Herrscherd/herrscher/core/internal/warnsink"
)

func TestStopLiveIsBoundedWhenTheWarningWriterStalls(t *testing.T) {
	const grace = 5 * time.Second
	warnings := warntest.NewGate("stalled-warning")
	t.Cleanup(warnings.Open)
	h := newInflightHub(t, "stalled-"+turn.NewID(), grace, warnings)
	if _, err := h.warnings.Write([]byte("stalled-warning\n")); !errors.Is(err, warnsink.ErrLate) {
		t.Fatalf("write returned %v, want warnsink.ErrLate", err)
	}

	started := time.Now()
	h.stopLive()
	if elapsed := time.Since(started); elapsed > 2*time.Second {
		t.Fatalf("stopLive took %v behind a stalled warning writer with a %v grace, want under 2s", elapsed.Round(time.Millisecond), grace)
	}
}

func TestStopWithAFrozenWriterLosesOrLogsTheHubOverrun(t *testing.T) {
	logs := warntest.CaptureDefaultLog(t)
	warnings := warntest.NewGate("stalled-warning")
	t.Cleanup(warnings.Open)
	h := newInflightHub(t, "stalled-"+turn.NewID(), 5*time.Second, warnings)
	if _, err := h.warnings.Write([]byte("stalled-warning\n")); !errors.Is(err, warnsink.ErrLate) {
		t.Fatalf("write returned %v, want warnsink.ErrLate", err)
	}

	h.stopLive()
	h.closeWarnings()
	awaitLogged(t, logs, "unconfirmed=")
	counted := warntest.NotConfirmedLines(logs.String())[0]
	lost, unconfirmed := warntest.Field(counted, "lost"), warntest.Field(counted, "unconfirmed")
	if lost != "1" || unconfirmed != "1" {
		t.Fatalf("the hub overrun behind a frozen writer was counted lost=%s but the journal at Close reports unconfirmed=%s, want each loss announced", lost, unconfirmed)
	}
	warnings.Open()
	awaitSinkQuiet(t, h.sink)
	if written := strings.Contains(warnings.Out.String(), hubOverrunText(h, "")); written {
		t.Fatalf("the hub overrun was written and counted as lost=%s", lost)
	}
}

func TestCloseWarningsLosesOrLogsAnUndrainedOverrun(t *testing.T) {
	logger, logs := warntest.NewLogger(nil)
	warnings := warntest.NewGate("stuck")
	t.Cleanup(warnings.Open)
	h := testHubLogged(t, &hub{messages: clitext.NewMessages(), warnings: warnings, teardownGrace: 300 * time.Millisecond}, logger)
	if _, err := h.warnings.Write([]byte("stuck\n")); !errors.Is(err, warnsink.ErrLate) {
		t.Fatalf("write returned %v, want warnsink.ErrLate", err)
	}

	h.closeWarnings()
	awaitLogged(t, logs, "unconfirmed=")
	counted := warntest.NotConfirmedLines(logs.String())[0]
	lost, unconfirmed := warntest.Field(counted, "lost"), warntest.Field(counted, "unconfirmed")
	if lost != "1" || unconfirmed != "1" {
		t.Fatalf("the undrained overrun behind a frozen writer was counted lost=%s but the journal at Close reports unconfirmed=%s, want each loss announced", lost, unconfirmed)
	}
	warnings.Open()
	awaitSinkQuiet(t, h.sink)
	if written := strings.Contains(warnings.Out.String(), hubOverrunText(h, "")); written {
		t.Fatalf("the undrained overrun was written and counted as lost=%s", lost)
	}
}
