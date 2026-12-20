package host

import (
	"io"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
)

func releasingQuietDriver(t *testing.T, gateway contracts.Gateway) (*sessionDriver, *func()) {
	t.Helper()
	var release func()
	table := newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil)
	table.quiet = noticeGate{store: storeWithWindow(t, windowAroundNoon()), now: quietNoon, after: func(_ time.Duration, fire func()) { release = fire }}
	driver := newSessionDriver(newHostMessages(), clitext.NewMessages(), "s1", []contracts.GatewaySet{{Gateway: gateway}}, nil, nil, io.Discard)
	table.register("s1", driver)
	return driver, &release
}

func countNoticeEvents(gateway *emittingNoticeGateway) int {
	count := 0
	for index := range gateway.events {
		if gateway.events[index].Notice != nil {
			count++
		}
	}
	return count
}

func lossReports(gateway *emittingNoticeGateway) []string {
	var texts []string
	for index := range gateway.events {
		if event := &gateway.events[index]; event.T == eventwire.EventStatus && event.Text != "" {
			texts = append(texts, event.Text)
		}
	}
	return texts
}

func drainReleased(t *testing.T, driver *sessionDriver, done func() bool) {
	t.Helper()
	deadline := time.After(10 * time.Second)
	for !done() {
		select {
		case relay := <-driver.relays:
			driver.relayEvent(t.Context(), relay)
		case <-deadline:
			t.Fatal("the held texts did not reach the gateway at the end of the quiet window")
		}
	}
}

func holdNotices(t *testing.T, driver *sessionDriver, gateway contracts.Gateway, count int) {
	t.Helper()
	for range count {
		notice := accountNotice()
		driver.relayEvent(t.Context(), relayedEvent{index: 0, gateway: contracts.GatewaySet{Gateway: gateway}, event: contracts.Event{T: eventwire.EventProject, Notice: &notice}, bypassElsewhere: true, notice: &notice})
	}
}

func TestQuietWindowReleasesEveryHeldNoticeWhenTheRelayQueueIsFull(t *testing.T) {
	gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	driver, release := releasingQuietDriver(t, gateway)
	for range cap(driver.relays) {
		driver.relays <- relayedEvent{index: 0, gateway: contracts.GatewaySet{Gateway: gateway}, event: contracts.Event{T: eventwire.EventProject, Text: "pad"}, bypassElsewhere: true, released: true}
	}
	holdNotices(t, driver, gateway, 40)

	go (*release)()
	time.Sleep(100 * time.Millisecond)
	drainReleased(t, driver, func() bool { return countNoticeEvents(gateway) == 40 })
	if texts := lossReports(gateway); len(texts) != 0 {
		t.Fatalf("%d loss reports for forty notices that all fit the queue, want none: %v", len(texts), texts)
	}
}

func TestQuietWindowCountsTheNoticesBeyondTheHeldBoundAndReportsThem(t *testing.T) {
	gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	driver, release := releasingQuietDriver(t, gateway)
	holdNotices(t, driver, gateway, maxHeldTexts+44)

	go (*release)()
	drainReleased(t, driver, func() bool {
		return countNoticeEvents(gateway) == maxHeldTexts && len(lossReports(gateway)) == 1
	})
	if texts := lossReports(gateway); !strings.Contains(texts[0], "44") {
		t.Fatalf("the loss report %q does not count the 44 notices lost beyond the bound", texts[0])
	}
}
