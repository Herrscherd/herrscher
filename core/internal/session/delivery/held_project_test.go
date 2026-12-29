package delivery

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
)

func projectRelay(chatGateway gateway.Gateway) Relay {
	return Relay{room: roomAt(0, chatGateway), event: contracts.Event{Body: contracts.ProjectEvent{Project: "lib"}}}
}

func TestAQueuedProjectRelayCutByTheStopIsCounted(t *testing.T) {
	chatGateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	driver, _ := quietDelivery(chatGateway)
	driver.relays <- projectRelay(chatGateway)
	driver.Stop(t.Context())

	if total := sumLossCounts(chatGateway); total != 1 {
		t.Fatalf("a queued project relay cut by the stop was told %d lost, want 1", total)
	}
}

func TestAProjectRelayArrivingAfterTheStopIsCounted(t *testing.T) {
	chatGateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	driver, _ := quietDelivery(chatGateway)
	driver.Stop(t.Context())

	driver.holdAndShowState(t.Context(), projectRelay(chatGateway))
	if held := len(driver.held); held != 0 {
		t.Fatalf("a project relay held after the stop stayed in the held list (%d items), want none", held)
	}
	if total := sumLossCounts(chatGateway); total != 1 {
		t.Fatalf("a project relay arriving after the stop was told %d lost, want 1", total)
	}
}

func TestAProjectRelayCountedAfterTheStopIsReportedOnce(t *testing.T) {
	chatGateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	driver, _ := quietDelivery(chatGateway)
	driver.Stop(t.Context())

	relay := projectRelay(chatGateway)
	driver.countAfterStop(t.Context(), roomAt(0, chatGateway), relay.unread())
	if total := sumLossCounts(chatGateway); total != 1 {
		t.Fatalf("a project relay counted after the stop was told %d lost, want 1", total)
	}
}
