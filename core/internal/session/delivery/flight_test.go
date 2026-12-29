package delivery

import (
	"bytes"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/plugin"
)

const flightGuard = 2500 * time.Millisecond

type gatedRecordingGateway struct {
	*noticeGateway

	gate   chan struct{}
	mu     sync.Mutex
	inside int
	peak   int
	events []contracts.Event
}

func (g *gatedRecordingGateway) Emit(event contracts.Event) {
	g.mu.Lock()
	g.inside++
	g.peak = max(g.peak, g.inside)
	g.mu.Unlock()
	<-g.gate
	g.mu.Lock()
	g.inside--
	g.events = append(g.events, event)
	g.mu.Unlock()
}

func (g *gatedRecordingGateway) undeliveredCounts() []int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return undeliveredCountsIn(g.events)
}

func (g *gatedRecordingGateway) peakConcurrency() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.peak
}

const firstGateway = 0

func openGate() chan struct{} {
	gate := make(chan struct{})
	close(gate)
	return gate
}

func awaitWithin(t *testing.T, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(flightGuard)
	for !condition() {
		if time.Now().After(deadline) {
			t.Fatalf("condition not met within %s", flightGuard)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func awaitInFlight(t *testing.T, driver *Delivery) {
	t.Helper()
	awaitWithin(t, func() bool {
		driver.mu.Lock()
		defer driver.mu.Unlock()
		return driver.inFlight[firstGateway]
	})
}

func awaitIdle(t *testing.T, driver *Delivery) {
	t.Helper()
	awaitWithin(t, func() bool {
		driver.mu.Lock()
		defer driver.mu.Unlock()
		return !driver.inFlight[firstGateway]
	})
}

func TestLossesCountedWhileAGatewayIsBusyAreAnnouncedAsOneTotal(t *testing.T) {
	gateway := &gatedRecordingGateway{noticeGateway: newNoticeGateway(), gate: make(chan struct{})}
	driver := deliveryTo(plugin.GatewaySet{Gateway: gateway})
	go driver.countAfterStop(t.Context(), roomAt(0, gateway), 1)
	awaitInFlight(t, driver)

	fillNoticeQueue(driver)
	for range 3 {
		driver.Notify(t.Context(), contracts.Notice{Code: contracts.CodeCompacted}, nil)
	}
	driver.flushUndelivered(t.Context())
	close(gateway.gate)
	awaitIdle(t, driver)
	driver.flushUndelivered(t.Context())
	driver.flushUndelivered(t.Context())

	if got := gateway.undeliveredCounts(); !slices.Equal(got, []int{3}) {
		t.Fatalf("reported counts = %v, want one report of 3 once the gateway is free", got)
	}
	if peak := gateway.peakConcurrency(); peak != 1 {
		t.Fatalf("gateway took %d emits at once, want one at a time", peak)
	}
}

func TestABusyGatewayDoesNotDelayAHealthyOneOutsideTheStop(t *testing.T) {
	blocked := &gatedRecordingGateway{noticeGateway: newNoticeGateway(), gate: make(chan struct{})}
	t.Cleanup(func() { close(blocked.gate) })
	healthy := &gatedRecordingGateway{noticeGateway: newNoticeGateway(), gate: openGate()}
	driver := deliveryTo(plugin.GatewaySet{Gateway: blocked}, plugin.GatewaySet{Gateway: healthy})
	driver.countUndelivered(roomAt(0, blocked), 1)
	go driver.flushUndelivered(t.Context())
	awaitInFlight(t, driver)
	driver.countUndelivered(roomAt(1, healthy), 1)
	go driver.flushUndelivered(t.Context())
	awaitWithin(t, func() bool { return len(healthy.undeliveredCounts()) == 1 })
	if got := healthy.undeliveredCounts(); !slices.Equal(got, []int{1}) {
		t.Fatalf("healthy gateway got counts %v, want [1]", got)
	}
}

func TestABusyGatewayDoesNotDelayAHealthyOneAtTheStop(t *testing.T) {
	blocked := &gatedRecordingGateway{noticeGateway: newNoticeGateway(), gate: make(chan struct{})}
	t.Cleanup(func() { close(blocked.gate) })
	healthy := &gatedRecordingGateway{noticeGateway: newNoticeGateway(), gate: openGate()}
	driver := deliveryTo(plugin.GatewaySet{Gateway: blocked}, plugin.GatewaySet{Gateway: healthy})
	driver.countUndelivered(roomAt(0, blocked), 1)
	go driver.flushUndelivered(t.Context())
	awaitInFlight(t, driver)
	driver.countUndelivered(roomAt(1, healthy), 1)

	returned := make(chan struct{})
	go func() {
		driver.Stop(t.Context())
		close(returned)
	}()
	awaitWithin(t, func() bool { return len(healthy.undeliveredCounts()) == 1 })
	select {
	case <-returned:
	case <-time.After(flightGuard):
		t.Fatal("stop did not return within the bound with a gateway that never takes the report")
	}
	if got := healthy.undeliveredCounts(); !slices.Equal(got, []int{1}) {
		t.Fatalf("healthy gateway got counts %v at the stop, want [1]", got)
	}
}

func TestAStopLogsAGatewayStillBusyWithItsCountOnce(t *testing.T) {
	gateway := &gatedRecordingGateway{noticeGateway: newNoticeGateway(), gate: make(chan struct{})}
	t.Cleanup(func() { close(gateway.gate) })
	var logs bytes.Buffer
	driver := deliveryTo(plugin.GatewaySet{Gateway: gateway})
	driver.log = slog.New(slog.NewTextHandler(&logs, nil))
	go driver.countAfterStop(t.Context(), roomAt(0, gateway), 1)
	awaitInFlight(t, driver)

	fillNoticeQueue(driver)
	driver.Notify(t.Context(), contracts.Notice{Code: contracts.CodeCompacted}, nil)
	driver.Notify(t.Context(), contracts.Notice{Code: contracts.CodeCompacted}, nil)
	driver.Stop(t.Context())

	if got := strings.Count(logs.String(), "previous report is still with the gateway"); got != 1 {
		t.Fatalf("refusals logged %d times, want once: %q", got, logs.String())
	}
	if !strings.Contains(logs.String(), "count=2") {
		t.Fatalf("logs = %q, want the refused count 2 logged", logs.String())
	}
}
