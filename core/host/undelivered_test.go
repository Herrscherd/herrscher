package host

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
)

func fillNoticeQueue(driver *sessionDriver) {
	for range cap(driver.notices) {
		driver.notices <- noticeDelivery{}
	}
}

func undeliveredCountsOf(gateway *emittingNoticeGateway) []int {
	return undeliveredCountsIn(gateway.events)
}

func undeliveredCountsIn(events []contracts.Event) []int {
	var counts []int
	for index := range events {
		notice := events[index].Notice
		if notice == nil || notice.Code != contracts.CodeNoticesUndelivered {
			continue
		}
		for _, arg := range notice.Args {
			if count, ok := arg.Value().(int); ok && arg.Kind() == contracts.ArgCount {
				counts = append(counts, count)
			}
		}
	}
	return counts
}

func undeliveredDriver(gateway *emittingNoticeGateway) *sessionDriver {
	return newSessionDriver(clitext.NewMessages(), clitext.NewMessages(), "s1", []contracts.GatewaySet{{Gateway: gateway}}, nil, nil, io.Discard)
}

func TestNoticesDroppedOnAFullQueueFromNotifyGatewaysAreReportedOnceWithTheirTotal(t *testing.T) {
	gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	driver := undeliveredDriver(gateway)
	fillNoticeQueue(driver)
	for range 5 {
		driver.notifyGateways(t.Context(), contracts.Notice{Code: contracts.CodeCompacted}, nil)
	}
	driver.flushUndelivered(t.Context())
	driver.flushUndelivered(t.Context())
	if got := undeliveredCountsOf(gateway); !slices.Equal(got, []int{5}) {
		t.Fatalf("reported counts = %v, want one report of 5", got)
	}
}

func TestNoticesDroppedOnAFullQueueFromTellAllGatewaysAreReportedOnceWithTheirTotal(t *testing.T) {
	gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	driver := undeliveredDriver(gateway)
	fillNoticeQueue(driver)
	for range 3 {
		driver.tellAllGateways(t.Context(), contracts.Notice{Code: contracts.CodeCompacted})
	}
	driver.flushUndelivered(t.Context())
	if got := undeliveredCountsOf(gateway); !slices.Equal(got, []int{3}) {
		t.Fatalf("reported counts = %v, want one report of 3", got)
	}
}

func TestEventsWithTextDroppedOnAFullRelayQueueAreReportedOnceWithTheirTotal(t *testing.T) {
	gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	driver := undeliveredDriver(gateway)
	fillRelayQueue(driver, gateway)
	for range 4 {
		driver.relayToGateways(t.Context(), contracts.Event{T: eventwire.EventReply, Text: "bonjour"})
	}
	driver.flushUndelivered(t.Context())
	driver.flushUndelivered(t.Context())
	if got := undeliveredCountsOf(gateway); !slices.Equal(got, []int{4}) {
		t.Fatalf("reported counts = %v, want one report of 4", got)
	}
}

func TestAnEventWithoutTextDroppedOnAFullRelayQueueIsNotCounted(t *testing.T) {
	gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	driver := undeliveredDriver(gateway)
	fillRelayQueue(driver, gateway)
	driver.relayToGateways(t.Context(), contracts.Event{T: eventwire.EventThinking})
	driver.flushUndelivered(t.Context())
	if got := undeliveredCountsOf(gateway); len(got) != 0 {
		t.Fatalf("reported counts = %v, want none for an event without text", got)
	}
}

func TestPendingUndeliveredNoticesAreReportedAtTheStopOnce(t *testing.T) {
	gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	driver := undeliveredDriver(gateway)
	fillNoticeQueue(driver)
	for range 2 {
		driver.notifyGateways(t.Context(), contracts.Notice{Code: contracts.CodeCompacted}, nil)
	}
	driver.stopHeld(t.Context())
	driver.flushUndelivered(t.Context())
	if got := undeliveredCountsOf(gateway); !slices.Equal(got, []int{2}) {
		t.Fatalf("reported counts = %v, want one report of 2 at the stop", got)
	}
}

func TestAnUndeliveredNoticeAfterTheStopIsLoggedAndNotEmitted(t *testing.T) {
	gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	driver := undeliveredDriver(gateway)
	driver.stopHeld(t.Context())
	driver.countUndelivered(0, contracts.GatewaySet{Gateway: gateway}, 1)
	if got := undeliveredCountsOf(gateway); len(got) != 0 {
		t.Fatalf("reported counts = %v, want none after the stop", got)
	}
}

func TestAProjectChangeDroppedOnBothFullQueuesIsReportedOnceAsTwo(t *testing.T) {
	gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	driver := undeliveredDriver(gateway)
	fillNoticeQueue(driver)
	fillRelayQueue(driver, gateway)
	changes := driverProjectChanges(driver)
	changes.ProjectChanged("s1", "lib", contracts.Notice{Code: contracts.CodeSessionProjectSet})
	driver.flushUndelivered(t.Context())
	if got := undeliveredCountsOf(gateway); !slices.Equal(got, []int{2}) {
		t.Fatalf("reported counts = %v, want one report of 2", got)
	}
}

func TestAProjectChangeWithTheNoticeQueuedAndTheRelayFullIsCountedOnce(t *testing.T) {
	gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	driver := undeliveredDriver(gateway)
	fillRelayQueue(driver, gateway)
	driverProjectChanges(driver).ProjectChanged("s1", "lib", contracts.Notice{Code: contracts.CodeSessionProjectSet})
	driver.flushUndelivered(t.Context())
	if got := undeliveredCountsOf(gateway); !slices.Equal(got, []int{1}) {
		t.Fatalf("reported counts = %v, want one report of 1", got)
	}
	if len(driver.notices) != 1 {
		t.Fatalf("queued notices = %d, want the notice queued once", len(driver.notices))
	}
}

func TestAProjectChangeWithTheNoticeFullAndTheRelayQueuedIsCountedOnce(t *testing.T) {
	gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	driver := undeliveredDriver(gateway)
	fillNoticeQueue(driver)
	driverProjectChanges(driver).ProjectChanged("s1", "lib", contracts.Notice{Code: contracts.CodeSessionProjectSet})
	driver.flushUndelivered(t.Context())
	if got := undeliveredCountsOf(gateway); !slices.Equal(got, []int{1}) {
		t.Fatalf("reported counts = %v, want one report of 1", got)
	}
	if len(driver.relays) != 1 {
		t.Fatalf("queued relays = %d, want the event queued once", len(driver.relays))
	}
}

func driverProjectChanges(driver *sessionDriver) projectChanges {
	return projectChanges{
		notices: &sessionNotices{},
		tell:    func(_ string, notice contracts.Notice) { driver.tellAllGateways(context.Background(), notice) },
		relay:   func(_ string, event contracts.Event) { driver.relayToGateways(context.Background(), event) },
	}
}

func TestAStopBoundsAnUndeliveredReportToAGatewayThatDoesNotTakeIt(t *testing.T) {
	gateway := &blockingNoticeGateway{noticeGateway: newNoticeGateway(), gate: make(chan struct{})}
	t.Cleanup(func() { close(gateway.gate) })
	driver := newSessionDriver(clitext.NewMessages(), clitext.NewMessages(), "s1", []contracts.GatewaySet{{Gateway: gateway}}, nil, nil, io.Discard)
	fillNoticeQueue(driver)
	driver.notifyGateways(t.Context(), contracts.Notice{Code: contracts.CodeCompacted}, nil)

	returned := make(chan struct{})
	go func() {
		driver.stopHeld(t.Context())
		close(returned)
	}()
	select {
	case <-returned:
	case <-time.After(flightGuard):
		t.Fatal("stop did not return within 2.5s with a gateway that never takes the report")
	}
}

func TestAFlushDoesNotBlockOnAGatewayThatDoesNotTakeTheReport(t *testing.T) {
	gateway := &blockingNoticeGateway{noticeGateway: newNoticeGateway(), gate: make(chan struct{})}
	t.Cleanup(func() { close(gateway.gate) })
	driver := newSessionDriver(clitext.NewMessages(), clitext.NewMessages(), "s1", []contracts.GatewaySet{{Gateway: gateway}}, nil, nil, io.Discard)
	fillNoticeQueue(driver)
	driver.notifyGateways(t.Context(), contracts.Notice{Code: contracts.CodeCompacted}, nil)

	returned := make(chan struct{})
	go func() {
		driver.flushUndelivered(t.Context())
		close(returned)
	}()
	select {
	case <-returned:
	case <-time.After(flightGuard):
		t.Fatal("flush did not return within 2.5s with a gateway that never takes the report")
	}
}

type countingStallGateway struct {
	*noticeGateway

	gate  chan struct{}
	calls atomic.Int32
}

func (g *countingStallGateway) Emit(contracts.Event) {
	g.calls.Add(1)
	<-g.gate
}

func TestAStalledStopLogsTheTimeoutAndAfterwardsEmitsNothingMore(t *testing.T) {
	gateway := &countingStallGateway{noticeGateway: newNoticeGateway(), gate: make(chan struct{})}
	t.Cleanup(func() { close(gateway.gate) })
	var logs bytes.Buffer
	driver := newSessionDriver(clitext.NewMessages(), clitext.NewMessages(), "s1", []contracts.GatewaySet{{Gateway: gateway}}, nil, nil, io.Discard)
	driver.noticeLog = slog.New(slog.NewTextHandler(&logs, nil))
	fillNoticeQueue(driver)
	driver.notifyGateways(t.Context(), contracts.Notice{Code: contracts.CodeCompacted}, nil)

	returned := make(chan struct{})
	go func() {
		driver.stopHeld(t.Context())
		close(returned)
	}()
	select {
	case <-returned:
	case <-time.After(flightGuard):
		t.Fatal("stop did not return within 2.5s with a gateway that never takes the report")
	}
	if !strings.Contains(logs.String(), "not confirmed by the gateway within the delay") {
		t.Fatalf("logs = %q, want the stalled report to be logged", logs.String())
	}
	before := gateway.calls.Load()
	driver.countUndelivered(0, contracts.GatewaySet{Gateway: gateway}, 1)
	driver.flushUndelivered(t.Context())
	if after := gateway.calls.Load(); after != before {
		t.Fatalf("gateway emits went from %d to %d after the stop, want none", before, after)
	}
}
