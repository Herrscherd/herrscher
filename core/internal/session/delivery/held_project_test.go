package delivery

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/eventwire"
)

func projectRelay(gateway contracts.Gateway) Relay {
	return Relay{room: roomAt(0, gateway), event: contracts.Event{T: eventwire.EventProject, Project: "lib"}}
}

func TestAQueuedProjectRelayCutByTheStopIsCounted(t *testing.T) {
	gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	driver, _ := quietDelivery(gateway)
	driver.relays <- projectRelay(gateway)
	driver.Stop(t.Context())

	if total := sumLossCounts(gateway); total != 1 {
		t.Fatalf("a queued project relay cut by the stop was told %d lost, want 1", total)
	}
}

func TestAProjectRelayArrivingAfterTheStopIsCounted(t *testing.T) {
	gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	driver, _ := quietDelivery(gateway)
	driver.Stop(t.Context())

	driver.holdAndShowState(t.Context(), projectRelay(gateway))
	if held := len(driver.held); held != 0 {
		t.Fatalf("a project relay held after the stop stayed in the held list (%d items), want none", held)
	}
	if total := sumLossCounts(gateway); total != 1 {
		t.Fatalf("a project relay arriving after the stop was told %d lost, want 1", total)
	}
}

func TestAProjectRelayCountedAfterTheStopIsReportedOnce(t *testing.T) {
	gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	driver, _ := quietDelivery(gateway)
	driver.Stop(t.Context())

	relay := projectRelay(gateway)
	driver.countAfterStop(t.Context(), roomAt(0, gateway), relay.unread())
	if total := sumLossCounts(gateway); total != 1 {
		t.Fatalf("a project relay counted after the stop was told %d lost, want 1", total)
	}
}
