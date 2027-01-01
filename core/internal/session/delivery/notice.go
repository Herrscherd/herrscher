package delivery

import (
	"context"
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/session/audience"
)

type noticeDelivery struct {
	sink      gateway.NoticeSink
	conv      contracts.Conversation
	lang      func() i18n.Language
	notice    contracts.Notice
	room      audience.Room
	fallback  func() contracts.Event
	agreement bool
	released  bool
}

type outcome int

const (
	outcomeQueued outcome = iota
	outcomeHeld
	outcomeDropped
	outcomeFull
)

// Notify gives a notice to the followers that show notices themselves. Those
// that fail to show it get the event of fallback instead, when there is one.
func (d *Delivery) Notify(ctx context.Context, notice contracts.Notice, fallback func() contracts.Event) {
	for _, room := range d.needs.Audience.Rooms(audience.Stream) {
		if d.queueNative(ctx, room, notice, fallback) == outcomeFull {
			d.countUndelivered(room, 1)
		}
	}
}

// Offer gives a notice to one follower and reports whether it was taken, to
// show now or at the end of the quiet hours.
func (d *Delivery) Offer(ctx context.Context, room audience.Room, notice contracts.Notice, fallback func() contracts.Event) bool {
	result := d.queueNative(ctx, room, notice, fallback)
	return result == outcomeQueued || result == outcomeHeld
}

// Tell gives a notice to every follower, as text to those that show no notice.
func (d *Delivery) Tell(ctx context.Context, notice contracts.Notice) {
	d.tellRooms(ctx, d.needs.Audience.Rooms(audience.Stream), notice, false)
}

// TellAgreement gives a notice about an agreement to give to every follower
// that receives agreements. The quiet hours never keep it back.
func (d *Delivery) TellAgreement(ctx context.Context, notice contracts.Notice) {
	d.tellRooms(ctx, d.needs.Audience.Rooms(audience.Agreement), notice, true)
}

func (d *Delivery) tellRooms(ctx context.Context, rooms []audience.Room, notice contracts.Notice, agreement bool) {
	for _, room := range rooms {
		if room.Gateway != nil {
			d.tellRoom(ctx, room, notice, agreement)
		}
	}
}

func (d *Delivery) tellRoom(ctx context.Context, room audience.Room, notice contracts.Notice, agreement bool) {
	sink, ok := gateway.Degrade(room.Gateway).(gateway.NoticeSink)
	if !ok {
		return
	}
	if d.queueOrHold(ctx, noticeDelivery{sink: sink, conv: d.needs.Audience.Conversation(room), lang: d.needs.Spoken, notice: notice, room: room, agreement: agreement}) == outcomeFull {
		d.countUndelivered(room, 1)
	}
}

func (d *Delivery) queueNative(ctx context.Context, room audience.Room, notice contracts.Notice, fallback func() contracts.Event) outcome {
	sink, ok := room.Gateway.(gateway.NoticeSink)
	if !ok {
		return outcomeDropped
	}
	return d.queueOrHold(ctx, noticeDelivery{sink: sink, conv: d.needs.Audience.Conversation(room), lang: d.needs.Language, notice: notice, room: room, fallback: fallback})
}

func (d *Delivery) queueOrHold(ctx context.Context, delivery noticeDelivery) outcome {
	if d.needs.Quiet.Holds(delivery.notice, delivery.agreement) {
		d.holdNotice(ctx, delivery)
		return outcomeHeld
	}
	queued, closed := d.queueNotice(delivery)
	switch {
	case queued:
		return outcomeQueued
	case closed:
		d.log.Warn("notice arrived after the session stopped, counted as lost", keyCode, delivery.notice.Code)
		d.countAfterStop(ctx, delivery.room, 1)
		return outcomeDropped
	default:
		d.log.Warn("notice dropped, the gateway's queue is full", keyCode, delivery.notice.Code, keyGateway, delivery.conv.Gateway)
		return outcomeFull
	}
}

func (d *Delivery) queueNotice(delivery noticeDelivery) (bool, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return false, true
	}
	select {
	case d.notices <- delivery:
		return true, false
	default:
		return false, false
	}
}

func (d *Delivery) deliverNotices(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case delivery := <-d.notices:
			if ctx.Err() != nil {
				d.countAfterStop(ctx, delivery.room, 1)
				continue
			}
			d.deliverNotice(ctx, delivery)
		}
	}
}

func (d *Delivery) deliverNotice(parent context.Context, delivery noticeDelivery) {
	if d.needs.Audience.Released(delivery.conv.Gateway) {
		d.log.Warn("notice for a gateway no longer followed not sent", keyCode, delivery.notice.Code, keyGateway, delivery.conv.Gateway)
		d.countReleasedDrop(1)
		return
	}
	if !delivery.released && d.needs.Quiet.Holds(delivery.notice, delivery.agreement) {
		d.holdNotice(parent, delivery)
		return
	}
	if !d.admitsBody(delivery.conv.Gateway, contracts.StatusNoticeEvent{Notice: delivery.notice}) {
		d.log.Debug("notice cut by the notice routes for this gateway", keyCode, delivery.notice.Code, keyGateway, delivery.conv.Gateway)
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(parent), NoticeWait)
	defer cancel()
	_, err := delivery.sink.Notify(ctx, delivery.conv, delivery.lang(), delivery.notice)
	if err == nil || errors.Is(err, gateway.ErrNoticeFallbackPosted) {
		return
	}
	if delivery.fallback == nil {
		d.log.Warn("notice not delivered", keyCode, delivery.notice.Code, keyGateway, delivery.conv.Gateway, keyErr, err)
		if delivery.released {
			d.relayOrWait(ctx, Relay{room: delivery.room, released: true, bypassElsewhere: true, lost: 1})
		}
		return
	}
	obs.LogCleanup(err)
	d.relayOrWait(ctx, Relay{room: delivery.room, event: delivery.fallback(), notice: &delivery.notice})
}
