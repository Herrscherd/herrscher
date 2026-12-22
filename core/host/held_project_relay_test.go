package host

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/eventwire"
)

func projectRelay(gateway contracts.Gateway) relayedEvent {
	return relayedEvent{index: 0, gateway: contracts.GatewaySet{Gateway: gateway}, event: contracts.Event{T: eventwire.EventProject, Project: "lib"}}
}

func TestAQueuedProjectRelayCutByTheStopIsCounted(t *testing.T) {
	gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	driver, _ := releasingQuietDriver(t, gateway)
	driver.relays <- projectRelay(gateway)
	driver.stopHeld(t.Context())

	if total := sumLossCounts(gateway); total != 1 {
		t.Fatalf("a queued project relay cut by the stop was told %d lost, want 1", total)
	}
}

func TestAProjectRelayArrivingAfterTheStopIsCounted(t *testing.T) {
	gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	driver, _ := releasingQuietDriver(t, gateway)
	driver.stopHeld(t.Context())

	driver.holdRelay(t.Context(), projectRelay(gateway))
	if held := len(driver.held.items); held != 0 {
		t.Fatalf("a project relay held after the stop stayed in the held list (%d items), want none", held)
	}
	if total := sumLossCounts(gateway); total != 1 {
		t.Fatalf("a project relay arriving after the stop was told %d lost, want 1", total)
	}
}

func TestAProjectRelayCountedAfterTheStopIsReportedOnce(t *testing.T) {
	gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	driver, _ := releasingQuietDriver(t, gateway)
	driver.stopHeld(t.Context())

	driver.countAfterStop(t.Context(), 0, contracts.GatewaySet{Gateway: gateway}, unreadCount(projectRelay(gateway)))
	if total := sumLossCounts(gateway); total != 1 {
		t.Fatalf("a project relay counted after the stop was told %d lost, want 1", total)
	}
}
