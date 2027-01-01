package delivery

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/internal/session/audience"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"
)

type quietHours struct {
	mu      sync.Mutex
	running bool
	release func()
}

func (q *quietHours) Holds(_ contracts.Notice, agreement bool) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.running && !agreement
}

func (q *quietHours) HoldsEvent(event contracts.Event) bool {
	return eventview.Of(event).Notice != nil && q.Holds(*eventview.Of(event).Notice, false)
}

func (q *quietHours) Arm(release func()) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.release = release
}

func (q *quietHours) end() {
	q.mu.Lock()
	release := q.release
	q.mu.Unlock()
	release()
}

type namedGateway struct{ kind string }

func (g namedGateway) Manifest() contracts.Manifest { return contracts.Manifest{Kind: g.kind} }

func (namedGateway) Post(context.Context, contracts.Conversation, string) (contracts.MessageID, error) {
	return "", nil
}

func (namedGateway) Reply(context.Context, contracts.Conversation, contracts.MessageID, string) (contracts.MessageID, error) {
	return "", nil
}

func (namedGateway) React(context.Context, contracts.Conversation, contracts.MessageID, string) error {
	return nil
}

func (namedGateway) Menu(context.Context, contracts.Conversation, contracts.MessageID, string, []contracts.Choice) error {
	return nil
}

type noticeRecord struct {
	conv   contracts.Conversation
	lang   i18n.Language
	notice contracts.Notice
}

type noticeGateway struct {
	namedGateway

	delivered chan noticeRecord
	entered   chan struct{}
	release   chan struct{}
}

func newNoticeGateway() *noticeGateway {
	return &noticeGateway{delivered: make(chan noticeRecord, 8)}
}

func (g *noticeGateway) Notify(ctx context.Context, conv contracts.Conversation, lang i18n.Language, notice contracts.Notice) (contracts.MessageID, error) {
	if g.entered != nil {
		g.entered <- struct{}{}
	}
	if g.release != nil {
		select {
		case <-g.release:
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
	g.delivered <- noticeRecord{conv: conv, lang: lang, notice: notice}
	return "", nil
}

func awaitNotice(t *testing.T, chatGateway *noticeGateway) noticeRecord {
	t.Helper()
	select {
	case record := <-chatGateway.delivered:
		return record
	case <-time.After(2 * time.Second):
		t.Fatal("gateway received no notice")
	}
	return noticeRecord{}
}

type emittingNoticeGateway struct {
	*noticeGateway

	events []contracts.Event
}

func (g *emittingNoticeGateway) Emit(event contracts.Event) {
	g.events = append(g.events, event)
}

type blockingNoticeGateway struct {
	*noticeGateway

	gate chan struct{}
}

func (g *blockingNoticeGateway) Emit(contracts.Event) {
	<-g.gate
}

type refusingNoticeSink struct{}

func (refusingNoticeSink) Notify(context.Context, contracts.Conversation, i18n.Language, contracts.Notice) (contracts.MessageID, error) {
	return "", errors.New("gateway down")
}

func inFrench() i18n.Language { return i18n.French }

func accountNotice() contracts.Notice {
	return contracts.Notice{Code: contracts.CodeAccountFallback, Args: []contracts.Arg{contracts.Text("From", "work"), contracts.Text("To", "perso")}}
}

func roomAt(place int, chatGateway gateway.Gateway) audience.Room {
	return audience.Room{GatewaySet: plugin.GatewaySet{Gateway: chatGateway}, Place: place}
}

func deliveryIn(hours Quiet, gateways ...plugin.GatewaySet) *Delivery {
	return New(Needs{
		Session:  "s1",
		Audience: audience.New("", audience.Following{Gateways: gateways}),
		Quiet:    hours,
		Stamp:    func(event contracts.Event) contracts.Event { return event },
		Language: inFrench,
		Spoken:   inFrench,
		After:    time.After,
		Log:      slog.New(slog.DiscardHandler),
	})
}

func deliveryTo(gateways ...plugin.GatewaySet) *Delivery {
	return deliveryIn(&quietHours{}, gateways...)
}

func quietDelivery(chatGateway gateway.Gateway) (*Delivery, *quietHours) {
	hours := &quietHours{running: true}
	return deliveryIn(hours, plugin.GatewaySet{Gateway: chatGateway}), hours
}

func follow(delivery *Delivery, gateways ...plugin.GatewaySet) {
	delivery.needs.Audience.Bind(audience.Following{Gateways: gateways})
	delivery.Followed()
}

func unfollow(delivery *Delivery, gone gateway.Gateway) {
	rooms := delivery.needs.Audience.Rooms(audience.Agreement)
	staying := make([]plugin.GatewaySet, 0, len(rooms)+1)
	for _, room := range rooms {
		staying = append(staying, room.GatewaySet)
	}
	delivery.needs.Audience.Bind(audience.Following{Gateways: append(staying, plugin.GatewaySet{Gateway: gone})})
	delivery.needs.Audience.Bind(audience.Following{Gateways: staying})
}
