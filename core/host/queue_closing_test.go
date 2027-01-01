package host

import (
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
	"github.com/Herrscherd/herrscher/core/internal/session/live"
	"github.com/Herrscherd/herrscher/core/internal/session/turnqueue"
	"github.com/Herrscherd/herrscher/core/localized"
)

func closingDriver(t *testing.T) (*live.Session, *socketTap) {
	t.Helper()
	tap := &socketTap{}
	driver := testDriver(driverNeeds{name: "api", link: bridgelink.New(make(chan contracts.Event, 1), make(chan contracts.Event, 1)), publish: tap.record, queueCapacity: 1})
	return driver, tap
}

func assertClosedError(t *testing.T, err error) {
	t.Helper()
	if !errors.Is(err, turnqueue.ErrClosed) {
		t.Fatalf("refusal = %v, want turnqueue.ErrClosed", err)
	}
	keyed, ok := errors.AsType[localized.SentinelError](err)
	if !ok || keyed.Key() != clitext.HostFaultQueueClosed {
		t.Fatalf("refusal %v carries no catalog key %q", err, clitext.HostFaultQueueClosed)
	}
}

func TestASessionSendAfterTheClosingIsRefusedWithTheClosingNotNotFound(t *testing.T) {
	driver, tap := closingDriver(t)
	sessions := idleTable()
	sessions.register(driver)
	driver.Backlog.Close(t.Context())
	err := sessions.Submit(t.Context(), "api", gateway.Inbound{Author: "leo", Text: "passerelle"})
	assertClosedError(t, err)
	if _, missing := errors.AsType[*live.NotRunningError](err); missing {
		t.Fatal("a closing session was reported as not found")
	}
	if got := abandonedTexts(tap.snapshot()); len(got) != 1 || got[0] != "passerelle" {
		t.Fatalf("abandoned %q, want the refused gateway message", got)
	}
}
