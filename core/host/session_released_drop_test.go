package host

import (
	"context"
	"io"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/audience"
)

type eventRecordingGateway struct {
	kindedGateway

	events []contracts.Event
}

func (g *eventRecordingGateway) Emit(event contracts.Event) {
	g.events = append(g.events, event)
}

func newReleasedDropDriver(survivors ...contracts.GatewaySet) *sessionDriver {
	return newSessionDriver(clitext.NewMessages(), "s1", survivors, nil, nil, io.Discard)
}

func TestTextsDroppedForAReleasedGatewayAreCountedOnceOnTheSurvivor(t *testing.T) {
	survivor := &eventRecordingGateway{kindedGateway: kindedGateway{kind: "survivor"}}
	released := &eventRecordingGateway{kindedGateway: kindedGateway{kind: "departed"}}
	driver := newReleasedDropDriver(contracts.GatewaySet{Gateway: survivor})
	releaseGateway(driver, released)
	held := contracts.Event{Text: "held"}
	for range 3 {
		driver.emitTo(context.Background(), roomAt(0, released), held)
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
	released := &eventRecordingGateway{kindedGateway: kindedGateway{kind: "departed"}}
	driver := newReleasedDropDriver()
	releaseGateway(driver, released)
	for range 2 {
		driver.emitTo(context.Background(), roomAt(0, released), contracts.Event{Text: "held"})
	}
	if len(released.events) != 0 || len(driver.held.undelivered) != 0 {
		t.Fatalf("a text with no gateway left was sent %d times or counted on a gateway %v", len(released.events), driver.held.undelivered)
	}
	if driver.held.stranded != 2 {
		t.Fatalf("texts dropped with no gateway left counted %d on the session, want 2", driver.held.stranded)
	}
}

func TestADroppedCountStaysOnItsSurvivorWhenAGatewayIsAddedLater(t *testing.T) {
	chat := &eventRecordingGateway{kindedGateway: kindedGateway{kind: "chat"}}
	relay := &eventRecordingGateway{kindedGateway: kindedGateway{kind: "relay"}}
	relayTwo := &eventRecordingGateway{kindedGateway: kindedGateway{kind: "relay2"}}
	driver := newReleasedDropDriver(contracts.GatewaySet{Gateway: chat}, contracts.GatewaySet{Gateway: relay})
	driver.bind(audience.Following{Gateways: []contracts.GatewaySet{{Gateway: relay}}})
	for range 2 {
		driver.emitTo(context.Background(), roomAt(0, chat), contracts.Event{Text: "held"})
	}
	driver.bind(audience.Following{Gateways: []contracts.GatewaySet{{Gateway: relay}, {Gateway: relayTwo}}})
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
	survivor := &eventRecordingGateway{kindedGateway: kindedGateway{kind: "survivor"}}
	driver := newReleasedDropDriver(contracts.GatewaySet{Gateway: survivor})
	sink := newNoticeGateway()
	releaseGateway(driver, &eventRecordingGateway{kindedGateway: kindedGateway{kind: "departed"}})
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
			survivor := &eventRecordingGateway{kindedGateway: kindedGateway{kind: "survivor"}}
			released := &eventRecordingGateway{kindedGateway: kindedGateway{kind: "departed"}}
			driver := newReleasedDropDriver(contracts.GatewaySet{Gateway: survivor})
			releaseGateway(driver, released)
			driver.emitTo(context.Background(), roomAt(0, released), report)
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
			released := &eventRecordingGateway{kindedGateway: kindedGateway{kind: "departed"}}
			driver := newReleasedDropDriver()
			releaseGateway(driver, released)
			driver.emitTo(context.Background(), roomAt(0, released), report)
			if driver.held.stranded != 3 {
				t.Fatalf("texts counted on the session = %d, want 3", driver.held.stranded)
			}
		})
	}
}

func TestAnUnreadLossReportKeepsItsCount(t *testing.T) {
	for name, report := range lossReportsOfThree() {
		t.Run(name, func(t *testing.T) {
			if got := unreadCount(relayedEvent{event: report}); got != 3 {
				t.Fatalf("unread report counts %d texts, want 3", got)
			}
		})
	}
}
