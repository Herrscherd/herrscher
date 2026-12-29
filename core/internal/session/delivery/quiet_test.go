package delivery

import (
	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/protocol"
)

func TestQuietHoursHoldCompactionNoticesOnTheGateway(t *testing.T) {
	gateway := newNoticeGateway()
	driver, _ := quietDelivery(gateway)
	set := driver.queueNative(t.Context(), roomAt(0, gateway), accountNotice(), nil)
	if set != outcomeHeld {
		t.Fatalf("a compaction notice during the quiet hours is %v, want held", set)
	}
	if held := len(driver.notices); held != 0 {
		t.Fatalf("%d compaction notices queued during the quiet hours, want none", held)
	}
}

func TestQuietHoursHoldRelayedNoticesOnTheGateway(t *testing.T) {
	gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	driver, _ := quietDelivery(gateway)
	notice := accountNotice()

	driver.Relay(t.Context(), contracts.Event{Body: contracts.ProjectEvent{Notice: &notice}})
	driver.Show(t.Context(), <-driver.relays, false)
	if len(gateway.events) != 1 || eventview.Of(gateway.events[0]).Notice != nil || eventview.Of(gateway.events[0]).Text != "" {
		t.Fatalf("during the quiet hours the gateway got %+v, want the state without the notice", gateway.events)
	}
	if held := len(driver.held); held != 1 {
		t.Fatalf("%d relayed notices held for the end of the quiet hours, want one", held)
	}
}

func TestQuietHoursHoldANoticeQueuedBeforeThem(t *testing.T) {
	gateway := newNoticeGateway()
	driver, _ := quietDelivery(gateway)
	driver.deliverNotice(t.Context(), noticeDelivery{sink: gateway, conv: contracts.Conversation{Gateway: "chat", ID: "chan-1"}, lang: inFrench, notice: accountNotice()})
	if len(gateway.delivered) != 0 {
		t.Fatalf("a notice queued before the window was delivered during it: %d delivered", len(gateway.delivered))
	}
}

func TestQuietHoursHoldARelayedNoticeQueuedBeforeThem(t *testing.T) {
	gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	driver, _ := quietDelivery(gateway)
	notice := accountNotice()
	driver.Show(t.Context(), Relay{room: roomAt(0, gateway), event: contracts.Event{Body: contracts.ProjectEvent{Notice: &notice}}, bypassElsewhere: true}, false)
	if len(gateway.events) != 1 || eventview.Of(gateway.events[0]).Notice != nil || eventview.Of(gateway.events[0]).Text != "" {
		t.Fatalf("a relayed notice queued before the window reached the gateway during it as %v, want the state without the notice", gateway.events)
	}
}

func TestQuietHoursHoldAFallbackRelayCarryingANotice(t *testing.T) {
	gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	driver, _ := quietDelivery(gateway)
	notice := accountNotice()
	failed, err := protocol.EncodeCompactionFailure(eventwire.CompactionFailure{Trigger: contracts.TriggerManual, Notice: &notice})
	if err != nil {
		t.Fatal(err)
	}

	driver.Show(t.Context(), Relay{room: roomAt(0, gateway), event: contracts.Event{T: contracts.EventCompactionFailed, Value: failed}, bypassElsewhere: true, notice: &notice}, false)

	if len(gateway.events) != 1 {
		t.Fatalf("a fallback relay carrying a notice reached the gateway %d times during the quiet hours, want its state once", len(gateway.events))
	}
	got := gateway.events[0]
	failure, err := eventwire.DecodeCompactionFailure(got.Value)
	if err != nil {
		t.Fatal(err)
	}
	if eventview.Of(got).Notice != nil || eventview.Of(got).Text != "" || failure.Notice != nil {
		t.Fatalf("the notice of a fallback relay leaked to the gateway during the quiet hours: %+v", got)
	}
}

func TestQuietHoursHoldTheNoticeOfACompactedFallback(t *testing.T) {
	gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	driver, _ := quietDelivery(gateway)
	notice := accountNotice()
	compacted, err := protocol.EncodeCompactionDone(eventwire.CompactionDone{Trigger: contracts.TriggerManual, Notice: &notice})
	if err != nil {
		t.Fatal(err)
	}

	driver.Show(t.Context(), Relay{room: roomAt(0, gateway), event: contracts.Event{T: contracts.EventCompactionDone, Value: compacted, Tokens: 3}, bypassElsewhere: true, notice: &notice}, false)

	if len(gateway.events) != 1 {
		t.Fatalf("a compacted fallback reached the gateway %d times during the quiet hours, want its state once", len(gateway.events))
	}
	got := gateway.events[0]
	done, err := eventwire.DecodeCompactionDone(got.Value)
	if err != nil {
		t.Fatal(err)
	}
	if eventview.Of(got).Notice != nil || eventview.Of(got).Text != "" || done.Notice != nil {
		t.Fatalf("the notice of a compacted fallback leaked to the gateway during the quiet hours: %+v", got)
	}
}
