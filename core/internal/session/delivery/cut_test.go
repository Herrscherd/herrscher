package delivery

import (
	"log/slog"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/internal/noticeroute"
	"github.com/Herrscherd/herrscher/core/internal/session/audience"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"
)

const cutProject = "alpha"

func messagesCutOnChat() noticeroute.Policy {
	return noticeroute.Policy{}.WithPlace(noticeroute.Place{Surface: "chat", Project: cutProject}, []noticeroute.PlaceSetting{{Stream: noticeroute.StreamMessages}})
}

func placedDelivery(policy noticeroute.Policy, hours Quiet, chatGateway *emittingNoticeGateway, origin *noticeroute.Origin) *Delivery {
	return New(Needs{
		Session:  "s1",
		Audience: audience.New("", audience.Following{Gateways: []plugin.GatewaySet{{Gateway: chatGateway}}}),
		Quiet:    hours,
		Stamp:    func(event contracts.Event) contracts.Event { return event },
		Routing:  func() noticeroute.Policy { return policy },
		PlaceOf: func(surface string) noticeroute.Place {
			return noticeroute.Place{Surface: surface, Project: cutProject}
		},
		Origin:   func() noticeroute.Origin { return *origin },
		Language: inFrench,
		Spoken:   inFrench,
		After:    time.After,
		Log:      slog.New(slog.DiscardHandler),
	})
}

func messageBodies() []contracts.EventBody {
	return []contracts.EventBody{
		contracts.ChunkEvent{Text: "en cours"},
		contracts.ThinkingEvent{Text: "pense"},
		contracts.StatusToolEvent{},
		contracts.StatusTextEvent{Text: "etat"},
		contracts.HumanEvent{Text: "copie"},
		contracts.ReplyEvent{Text: "reponse"},
	}
}

func TestEveryKindOfMessageStaysOutOfACutSalonWithoutItsOrigin(t *testing.T) {
	for _, body := range messageBodies() {
		chatGateway := namedEmitter("chat")
		origin := noticeroute.Origin{}
		driver := placedDelivery(messagesCutOnChat(), &quietHours{}, chatGateway, &origin)

		driver.Emit(t.Context(), roomAt(0, chatGateway), contracts.Event{Body: body})

		if len(chatGateway.events) != 0 {
			t.Fatalf("%T reached a salon that cut messages, without an origin", body)
		}
	}
}

func TestEveryKindOfMessageReachesTheCutSalonOfItsOwnOrigin(t *testing.T) {
	for _, body := range messageBodies() {
		chatGateway := namedEmitter("chat")
		origin := noticeroute.Origin{Surface: "chat", Known: true}
		driver := placedDelivery(messagesCutOnChat(), &quietHours{}, chatGateway, &origin)

		driver.Emit(t.Context(), roomAt(0, chatGateway), contracts.Event{Body: body})

		if len(chatGateway.events) != 1 {
			t.Fatalf("%T from the salon it came from reached the cut salon %d times, want once", body, len(chatGateway.events))
		}
	}
}

func TestAMessageOfAnotherGatewayStaysOutOfTheCutSalon(t *testing.T) {
	chatGateway := namedEmitter("chat")
	origin := noticeroute.Origin{Surface: "pager", Known: true}
	driver := placedDelivery(messagesCutOnChat(), &quietHours{}, chatGateway, &origin)

	driver.Emit(t.Context(), roomAt(0, chatGateway), contracts.Event{Body: contracts.ReplyEvent{Text: "reponse"}})

	if len(chatGateway.events) != 0 {
		t.Fatal("a reply to a message from another gateway reached the cut salon")
	}
}

func TestAMessageRefusedAtItsEntryIsNotCountedAsLost(t *testing.T) {
	chatGateway := namedEmitter("chat")
	origin := noticeroute.Origin{}
	driver := placedDelivery(messagesCutOnChat(), &quietHours{}, chatGateway, &origin)

	driver.Relay(t.Context(), contracts.Event{Body: contracts.ChunkEvent{Text: "en cours"}})

	driver.mu.Lock()
	defer driver.mu.Unlock()
	if len(driver.relays) != 0 || len(driver.lost) != 0 || len(driver.cut) != 0 {
		t.Fatalf("a message the cut refused took a place in the queue: relays %d, lost %v, cut %v", len(driver.relays), driver.lost, driver.cut)
	}
}

func TestAHeldReplyIsReleasedAfterAnotherTurnStarts(t *testing.T) {
	chatGateway := namedEmitter("chat")
	hours := &quietHours{running: true}
	origin := noticeroute.Origin{Surface: "chat", Known: true}
	driver := placedDelivery(messagesCutOnChat(), hours, chatGateway, &origin)

	driver.Hold(t.Context(), roomAt(0, chatGateway), contracts.Event{Body: contracts.ReplyEvent{Text: "reponse"}})
	origin = noticeroute.Origin{}
	go hours.end()

	select {
	case relay := <-driver.relays:
		driver.Show(t.Context(), relay, false)
	case <-time.After(2 * time.Second):
		t.Fatal("the held reply was not released at the end of the quiet hours")
	}

	for _, event := range chatGateway.events {
		if eventview.Of(event).Text == "reponse" {
			return
		}
	}
	t.Fatalf("the reply of the cut salon was lost when another turn started, events %+v", chatGateway.events)
}

func TestACutMessageIsNotHeldByTheQuietHours(t *testing.T) {
	chatGateway := namedEmitter("chat")
	origin := noticeroute.Origin{}
	driver := placedDelivery(messagesCutOnChat(), &quietHours{running: true}, chatGateway, &origin)

	driver.Hold(t.Context(), roomAt(0, chatGateway), contracts.Event{Body: contracts.ChunkEvent{Text: "en cours"}})

	driver.mu.Lock()
	defer driver.mu.Unlock()
	if len(driver.held) != 0 {
		t.Fatalf("the quiet hours kept %d texts the cut refused, want none", len(driver.held))
	}
}
