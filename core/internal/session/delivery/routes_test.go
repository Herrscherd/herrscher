package delivery

import (
	"log/slog"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/internal/noticeroute"
	"github.com/Herrscherd/herrscher/core/internal/session/audience"
)

func routedDelivery(policy noticeroute.Policy, hours Quiet, chatGateway *emittingNoticeGateway) *Delivery {
	return New(Needs{
		Session:  "s1",
		Audience: audience.New("", audience.Following{Gateways: []plugin.GatewaySet{{Gateway: chatGateway}}}),
		Quiet:    hours,
		Stamp:    func(event contracts.Event) contracts.Event { return event },
		Routing:  func() noticeroute.Policy { return policy },
		Language: inFrench,
		Spoken:   inFrench,
		After:    time.After,
		Log:      slog.New(slog.DiscardHandler),
	})
}

func turnCeiling() contracts.Event {
	return contracts.Event{Body: contracts.StatusNoticeEvent{Notice: contracts.Notice{Code: contracts.CodeTurnTokenCeiling}}}
}

func cutOnChat() noticeroute.Policy {
	return noticeroute.Policy{}.With(noticeroute.Turn, "chat", false)
}

func namedEmitter(kind string) *emittingNoticeGateway {
	gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	gateway.kind = kind
	return gateway
}

func TestACutNoticeIsNotShownOnItsGateway(t *testing.T) {
	chatGateway := namedEmitter("chat")
	driver := routedDelivery(cutOnChat(), &quietHours{}, chatGateway)

	driver.Emit(t.Context(), roomAt(0, chatGateway), turnCeiling())

	if len(chatGateway.events) != 0 {
		t.Fatalf("the gateway that cut the event got %+v, want nothing", chatGateway.events)
	}
}

func TestAnotherNoticeIsShownOnTheGatewayThatCutTheTurn(t *testing.T) {
	chatGateway := namedEmitter("chat")
	driver := routedDelivery(cutOnChat(), &quietHours{}, chatGateway)

	driver.Emit(t.Context(), roomAt(0, chatGateway), contracts.Event{Body: contracts.StatusNoticeEvent{Notice: accountNotice()}})
	driver.Emit(t.Context(), roomAt(0, chatGateway), contracts.Event{Body: contracts.StatusTextEvent{Text: "budget reached"}})

	if len(chatGateway.events) != 2 {
		t.Fatalf("the gateway got %d events, want the quota notice and the status text", len(chatGateway.events))
	}
}

func TestACutNoticeIsNotHeldByTheQuietHours(t *testing.T) {
	chatGateway := namedEmitter("chat")
	hours := &quietHours{running: true}
	driver := routedDelivery(cutOnChat(), hours, chatGateway)

	driver.Hold(t.Context(), roomAt(0, chatGateway), turnCeiling())

	driver.mu.Lock()
	held := len(driver.held)
	driver.mu.Unlock()
	if held != 0 {
		t.Fatalf("the quiet hours kept %d texts of a notice the gateway cut, want none", held)
	}
}
