package delivery

import (
	"context"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/plugin"
)

type eventRecordingGateway struct {
	namedGateway

	events []contracts.Event
}

func (g *eventRecordingGateway) Emit(event contracts.Event) {
	g.events = append(g.events, event)
}

func TestTextsDroppedForAReleasedGatewayAreCountedOnceOnTheSurvivor(t *testing.T) {
	survivor := &eventRecordingGateway{namedGateway: namedGateway{kind: "survivor"}}
	released := &eventRecordingGateway{namedGateway: namedGateway{kind: "departed"}}
	driver := deliveryTo(plugin.GatewaySet{Gateway: survivor})
	unfollow(driver, released)
	held := contracts.Event{Body: contracts.ChunkEvent{Text: "held"}}
	for range 3 {
		driver.Emit(context.Background(), roomAt(0, released), held)
	}
	if len(released.events) != 0 {
		t.Fatalf("the released gateway received %d events, want none", len(released.events))
	}
	driver.flushUndelivered(context.Background())
	if got := undeliveredCountsIn(survivor.events); len(got) != 1 || got[0] != 3 {
		t.Fatalf("survivor undelivered counts = %v, want one report of 3", got)
	}
}

func TestADroppedTextWithNoGatewayLeftIsCountedOnTheSession(t *testing.T) {
	released := &eventRecordingGateway{namedGateway: namedGateway{kind: "departed"}}
	driver := deliveryTo()
	unfollow(driver, released)
	for range 2 {
		driver.Emit(context.Background(), roomAt(0, released), contracts.Event{Body: contracts.ChunkEvent{Text: "held"}})
	}
	if len(released.events) != 0 || len(driver.undelivered) != 0 {
		t.Fatalf("a text with no gateway left was sent %d times or counted on a gateway %v", len(released.events), driver.undelivered)
	}
	if driver.stranded != 2 {
		t.Fatalf("texts dropped with no gateway left counted %d on the session, want 2", driver.stranded)
	}
}

func TestADroppedCountStaysOnItsSurvivorWhenAGatewayIsAddedLater(t *testing.T) {
	chat := &eventRecordingGateway{namedGateway: namedGateway{kind: "chat"}}
	relay := &eventRecordingGateway{namedGateway: namedGateway{kind: "relay"}}
	relayTwo := &eventRecordingGateway{namedGateway: namedGateway{kind: "relay2"}}
	driver := deliveryTo(plugin.GatewaySet{Gateway: chat}, plugin.GatewaySet{Gateway: relay})
	follow(driver, plugin.GatewaySet{Gateway: relay})
	for range 2 {
		driver.Emit(context.Background(), roomAt(0, chat), contracts.Event{Body: contracts.ChunkEvent{Text: "held"}})
	}
	follow(driver, plugin.GatewaySet{Gateway: relay}, plugin.GatewaySet{Gateway: relayTwo})
	driver.flushUndelivered(context.Background())
	if got := undeliveredCountsIn(relay.events); len(got) != 1 || got[0] != 2 {
		t.Fatalf("relay undelivered counts = %v, want one report of 2", got)
	}
	if got := undeliveredCountsIn(relayTwo.events); len(got) != 0 {
		t.Fatalf("a gateway added later received counts %v, want none", got)
	}
	if got := undeliveredCountsIn(chat.events); len(got) != 0 {
		t.Fatalf("the released gateway received counts %v, want none", got)
	}
}

func TestANoticeForAReleasedGatewayIsNotSentAndCountedOnTheSurvivor(t *testing.T) {
	survivor := &eventRecordingGateway{namedGateway: namedGateway{kind: "survivor"}}
	driver := deliveryTo(plugin.GatewaySet{Gateway: survivor})
	sink := newNoticeGateway()
	unfollow(driver, &eventRecordingGateway{namedGateway: namedGateway{kind: "departed"}})
	driver.deliverNotice(context.Background(), noticeDelivery{
		sink:   sink,
		conv:   contracts.Conversation{Gateway: "departed", ID: "chan"},
		notice: contracts.Notice{Code: contracts.CodeAccountNoQuota, Args: []contracts.Arg{contracts.Text("Backend", "chat"), contracts.Text("Account", "work")}},
		room:   roomAt(1, sink),
	})
	if len(sink.delivered) != 0 {
		t.Fatalf("the released gateway was sent %d notices, want none", len(sink.delivered))
	}
	driver.flushUndelivered(context.Background())
	if got := undeliveredCountsIn(survivor.events); len(got) != 1 || got[0] != 1 {
		t.Fatalf("survivor undelivered counts = %v, want one report of 1", got)
	}
}

func lossReportsOfThree() map[string]contracts.Event {
	return map[string]contracts.Event{"held notices lost": heldLossEvent(3), "undelivered notices": undeliveredEvent(3)}
}

func TestALossReportDroppedForAReleasedGatewayKeepsItsCount(t *testing.T) {
	for name, report := range lossReportsOfThree() {
		t.Run(name, func(t *testing.T) {
			survivor := &eventRecordingGateway{namedGateway: namedGateway{kind: "survivor"}}
			released := &eventRecordingGateway{namedGateway: namedGateway{kind: "departed"}}
			driver := deliveryTo(plugin.GatewaySet{Gateway: survivor})
			unfollow(driver, released)
			driver.Emit(context.Background(), roomAt(0, released), report)
			driver.flushUndelivered(context.Background())
			if got := undeliveredCountsIn(survivor.events); len(got) != 1 || got[0] != 3 {
				t.Fatalf("survivor undelivered counts = %v, want one report of 3", got)
			}
		})
	}
}

func TestALossReportDroppedWithNoGatewayLeftKeepsItsCount(t *testing.T) {
	for name, report := range lossReportsOfThree() {
		t.Run(name, func(t *testing.T) {
			released := &eventRecordingGateway{namedGateway: namedGateway{kind: "departed"}}
			driver := deliveryTo()
			unfollow(driver, released)
			driver.Emit(context.Background(), roomAt(0, released), report)
			if driver.stranded != 3 {
				t.Fatalf("texts counted on the session = %d, want 3", driver.stranded)
			}
		})
	}
}

func TestAnUnreadLossReportKeepsItsCount(t *testing.T) {
	for name, report := range lossReportsOfThree() {
		t.Run(name, func(t *testing.T) {
			relay := Relay{event: report}
			if got := relay.unread(); got != 3 {
				t.Fatalf("unread report counts %d texts, want 3", got)
			}
		})
	}
}
