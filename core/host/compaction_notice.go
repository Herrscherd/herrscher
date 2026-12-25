package host

import (
	"context"
	"errors"
	"slices"
	"strconv"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/protocol"

	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/historywire"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/redact"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
)

func (d *sessionDriver) failCompaction(ctx context.Context, trigger contracts.CompactTrigger, err error) {
	event := d.compactionFailure(trigger, err)
	d.tapEvent(d.stamp(event))
	if d.saidElsewhere {
		return
	}
	notice, queueable := d.renderableNotice(err)
	d.eachGatewayFor(deliveryStream, func(index int, gateway contracts.GatewaySet) {
		if d.quiet.Active() {
			d.emitToGateway(ctx, index, gateway, d.stamp(d.quietFailure(trigger)))
			return
		}
		if queueable {
			if outcome := d.queueNotice(ctx, index, gateway, notice, d.failedFallback(trigger, notice)); outcome == noticeQueued || outcome == noticeHeld {
				d.emitToGateway(ctx, index, gateway, d.stamp(d.quietFailure(trigger)))
				return
			}
		}
		d.emitToGateway(ctx, index, gateway, d.stamp(event))
	})
}

func (d *sessionDriver) renderableNotice(err error) (contracts.Notice, bool) {
	typed, ok := errors.AsType[contracts.NoticeError](err)
	if !ok || !deliverableNotice(typed.Notice()) {
		return contracts.Notice{}, false
	}
	return typed.Notice(), true
}

func deliverableNotice(notice contracts.Notice) bool {
	return isKnownNotice(notice) && rendersInEvery(notice, i18n.Languages())
}

func rendersInEvery(notice contracts.Notice, languages []i18n.Language) bool {
	return !slices.ContainsFunc(languages, func(lang i18n.Language) bool {
		return !noticeRenders(notice, lang)
	})
}

func noticeRenders(notice contracts.Notice, lang i18n.Language) bool {
	_, err := contracts.NewRenderer().Render(lang, notice)
	return err == nil
}

func (d *sessionDriver) compactionFailure(trigger contracts.CompactTrigger, err error) contracts.Event {
	payload := eventwire.CompactionFailure{Trigger: trigger}
	reason, known := knownCompactFailure(err)
	notice, isNotice := d.renderableNotice(err)
	switch {
	case isNotice:
		payload.Notice = &notice
	case known:
		payload.Reason = reason
	default:
		payload.Reason = eventwire.CompactReasonUnknown
		d.noticeLog.Warn("compaction failed", keySession, d.name, "trigger", trigger.String(), "err", redact.Output([]byte(err.Error())))
	}
	return d.encodedCompactionFailure(payload)
}

func (d *sessionDriver) quietFailure(trigger contracts.CompactTrigger) contracts.Event {
	return d.encodedCompactionFailure(eventwire.CompactionFailure{Trigger: trigger})
}

func (d *sessionDriver) failedFallback(trigger contracts.CompactTrigger, notice contracts.Notice) func() contracts.Event {
	return func() contracts.Event {
		return d.encodedCompactionFailure(eventwire.CompactionFailure{Trigger: trigger, Notice: &notice})
	}
}

func (d *sessionDriver) compactedFallback(trigger contracts.CompactTrigger, notice contracts.Notice, tokens int) func() contracts.Event {
	return func() contracts.Event {
		return d.compactionDone(trigger, &notice, "", tokens)
	}
}

func (d *sessionDriver) encodedCompactionFailure(payload eventwire.CompactionFailure) contracts.Event {
	value, err := protocol.EncodeCompactionFailure(payload)
	if err != nil {
		d.noticeLog.Warn("compaction failure not encoded", keySession, d.name, "err", err)
	}
	return contracts.Event{T: eventwire.EventCompactionFailed, Value: value}
}

func (d *sessionDriver) compactionDone(trigger contracts.CompactTrigger, notice *contracts.Notice, text string, tokens int) contracts.Event {
	value, err := protocol.EncodeCompactionDone(eventwire.CompactionDone{Trigger: trigger, Notice: notice})
	if err != nil {
		d.noticeLog.Warn("compaction done not encoded", keySession, d.name, "err", err)
	}
	return contracts.Event{T: eventwire.EventCompactionDone, Value: value, Text: text, Tokens: tokens}
}

func knownCompactFailure(err error) (string, bool) {
	switch {
	case errors.Is(err, bridgelink.ErrGone):
		return eventwire.CompactReasonBridgeGone, true
	case errors.Is(err, errNoCompactorFactory):
		return eventwire.CompactReasonNoCompactorFactory, true
	case errors.Is(err, errNilCompactor):
		return eventwire.CompactReasonNilCompactor, true
	case errors.Is(err, errNoCompactorPlugin):
		return eventwire.CompactReasonNoCompactorPlugin, true
	case errors.Is(err, historywire.ErrNoHistoryEditor):
		return eventwire.CompactReasonNoHistoryPort, true
	case errors.Is(err, errHistoryTimeout):
		return eventwire.CompactReasonHistoryTimeout, true
	case errors.Is(err, errCompactionTimeout):
		return eventwire.CompactReasonCompactionTimeout, true
	case errors.Is(err, bridgelink.ErrFull):
		return eventwire.CompactReasonTurnQueueFull, true
	case errors.Is(err, bridgelink.ErrFullAfterSend):
		return eventwire.CompactReasonTurnQueueFullAfterSend, true
	case errors.Is(err, bridgelink.ErrStopped):
		return eventwire.CompactReasonDemuxStopped, true
	case errors.Is(err, historywire.ErrHistoryTooLarge):
		return eventwire.CompactReasonHistoryTooLarge, true
	case errors.Is(err, errTooManyEdits):
		return eventwire.CompactReasonTooManyEdits, true
	}
	return "", false
}

func (d *sessionDriver) announceCompaction(ctx context.Context, trigger contracts.CompactTrigger, result contracts.CompactResult) {
	tokens := measuredTokens(result)
	if result.Notice.Code == 0 || !deliverableNotice(result.Notice) {
		d.fanOutHost(ctx, d.compactionDone(trigger, nil, result.Note, tokens))
		return
	}
	d.notifyGateways(ctx, result.Notice, d.compactedFallback(trigger, result.Notice, tokens))
	d.fanOut(ctx, d.compactionDone(trigger, nil, "", tokens))
}

func isKnownNotice(notice contracts.Notice) bool {
	return slices.Contains(contracts.Codes(), notice.Code)
}

type noticeDelivery struct {
	sink      contracts.NoticeSink
	conv      contracts.Conversation
	lang      languageSource
	notice    contracts.Notice
	index     int
	gateway   contracts.GatewaySet
	fallback  func() contracts.Event
	agreement bool
	released  bool
}

type relayedEvent struct {
	index           int
	gateway         contracts.GatewaySet
	event           contracts.Event
	bypassElsewhere bool
	notice          *contracts.Notice
	released        bool
	lost            int
}

func (d *sessionDriver) notifyGateways(ctx context.Context, notice contracts.Notice, fallback func() contracts.Event) {
	d.eachGatewayFor(deliveryStream, func(index int, gateway contracts.GatewaySet) {
		if d.queueNotice(ctx, index, gateway, notice, fallback) == noticeFull {
			d.countUndelivered(index, gateway, 1)
		}
	})
}

func (d *sessionDriver) notifyBackendNotice(ctx context.Context, event contracts.Event) {
	code, err := strconv.ParseUint(event.Value, 10, 16)
	if err != nil {
		d.noticeLog.Warn("backend notice dropped, its code is not a number", keySession, d.name, "value", event.Value)
		return
	}
	d.notifyGateways(ctx, contracts.Notice{Code: contracts.Code(code)}, nil)
	d.tapEvent(d.stamp(event))
}

func (d *sessionDriver) tellAllGateways(ctx context.Context, notice contracts.Notice) {
	d.eachGatewayFor(deliveryStream, func(index int, gateway contracts.GatewaySet) {
		if gateway.Gateway == nil {
			return
		}
		d.enqueueNotice(ctx, index, gateway, notice, false)
	})
}

func (d *sessionDriver) enqueueNotice(ctx context.Context, index int, gateway contracts.GatewaySet, notice contracts.Notice, agreement bool) {
	sink, ok := contracts.Degrade(gateway.Gateway).(contracts.NoticeSink)
	if !ok {
		return
	}
	if d.sendNoticeDelivery(ctx, noticeDelivery{sink: sink, conv: d.noticeConversation(gateway), lang: d.tellLanguage, notice: notice, index: index, gateway: gateway, agreement: agreement}) == noticeFull {
		d.countUndelivered(index, gateway, 1)
	}
}

func (d *sessionDriver) tellLanguage() i18n.Language {
	if lang := d.textLanguage()(); lang != 0 {
		return lang
	}
	return i18n.English
}

func (d *sessionDriver) queueNotice(ctx context.Context, index int, gateway contracts.GatewaySet, notice contracts.Notice, fallback func() contracts.Event) noticeSend {
	sink, ok := gateway.Gateway.(contracts.NoticeSink)
	if !ok {
		return noticeDropped
	}
	return d.sendNoticeDelivery(ctx, noticeDelivery{sink: sink, conv: d.noticeConversation(gateway), lang: d.textLanguage(), notice: notice, index: index, gateway: gateway, fallback: fallback})
}

func (d *sessionDriver) noticeConversation(gateway contracts.GatewaySet) contracts.Conversation {
	return contracts.Conversation{Gateway: gateway.Gateway.Manifest().Kind, ID: d.renderChannel(gateway)}
}

type noticeSend int

const (
	noticeQueued noticeSend = iota
	noticeHeld
	noticeDropped
	noticeFull
)

func (d *sessionDriver) sendNoticeDelivery(ctx context.Context, delivery noticeDelivery) noticeSend {
	if d.quiet.Holds(delivery.notice, delivery.agreement) {
		d.holdNotice(ctx, delivery)
		return noticeHeld
	}
	queued, closed := d.offerNotice(delivery)
	switch {
	case queued:
		return noticeQueued
	case closed:
		d.noticeLog.Warn("notice arrived after the session stopped, counted as lost", keySession, d.name, "code", delivery.notice.Code)
		d.countAfterStop(ctx, delivery.index, delivery.gateway, 1)
		return noticeDropped
	default:
		d.noticeLog.Warn("notice dropped, the gateway's queue is full", keySession, d.name, "code", delivery.notice.Code, "gateway", delivery.conv.Gateway)
		return noticeFull
	}
}

func (d *sessionDriver) deliverNotices(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case delivery := <-d.notices:
			if ctx.Err() != nil {
				d.countAfterStop(ctx, delivery.index, delivery.gateway, 1)
				continue
			}
			d.deliverNotice(ctx, delivery)
		}
	}
}

func (d *sessionDriver) deliverNotice(parent context.Context, delivery noticeDelivery) {
	if d.releasedKind(delivery.conv.Gateway) {
		d.noticeLog.Warn("notice for a gateway no longer followed not sent", keySession, d.name, "code", delivery.notice.Code, "gateway", delivery.conv.Gateway)
		d.countReleasedDrop(1)
		return
	}
	if !delivery.released && d.quiet.Holds(delivery.notice, delivery.agreement) {
		d.holdNotice(parent, delivery)
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(parent), noticeTimeout)
	defer cancel()
	_, err := delivery.sink.Notify(ctx, delivery.conv, delivery.lang(), delivery.notice)
	if err == nil || errors.Is(err, contracts.ErrNoticeFallbackPosted) {
		return
	}
	if delivery.fallback == nil {
		d.noticeLog.Warn("notice not delivered", keySession, d.name, "code", delivery.notice.Code, "gateway", delivery.conv.Gateway, "err", err)
		if delivery.released {
			d.relayNotice(ctx, relayedEvent{index: delivery.index, gateway: delivery.gateway, released: true, bypassElsewhere: true, lost: 1})
		}
		return
	}
	obs.LogCleanup(err)
	d.relayNotice(ctx, relayedEvent{index: delivery.index, gateway: delivery.gateway, event: delivery.fallback(), notice: &delivery.notice})
}

func (d *sessionDriver) relayNotice(ctx context.Context, relay relayedEvent) {
	queued, closed := d.queueRelay(relay)
	switch {
	case queued:
	case closed:
		d.countAfterStop(ctx, relay.index, relay.gateway, unreadCount(relay))
	default:
		select {
		case d.relays <- relay:
		case <-d.heldDone():
			d.countAfterStop(ctx, relay.index, relay.gateway, unreadCount(relay))
		}
	}
}

func (d *sessionDriver) relayToGateways(ctx context.Context, event contracts.Event) {
	d.eachGatewayFor(deliveryStream, func(index int, gateway contracts.GatewaySet) {
		if gateway.Gateway == nil {
			return
		}
		relay := relayedEvent{index: index, gateway: gateway, event: event, bypassElsewhere: true}
		queued, closed := d.queueRelay(relay)
		switch {
		case queued:
		case closed:
			d.noticeLog.Warn("event arrived after the session stopped, counted as lost", keySession, d.name, "event", event.T)
			d.countAfterStop(ctx, index, gateway, unreadCount(relay))
		default:
			d.noticeLog.Warn("event dropped, the relay queue is full", keySession, d.name, "event", event.T, "gateway", gateway.Gateway.Manifest().Kind)
			if lost := lostTexts(event); lost > 0 {
				d.countUndelivered(index, gateway, lost)
			}
		}
	})
}

func (d *sessionDriver) relayEvent(ctx context.Context, relay relayedEvent) {
	if d.saidElsewhere && !relay.bypassElsewhere {
		return
	}
	if relay.lost > 0 {
		d.emitToGateway(ctx, relay.index, relay.gateway, d.stamp(heldLossEvent(relay.lost)))
		return
	}
	if !relay.released && d.heldRelay(ctx, relay) {
		return
	}
	d.emitToGateway(ctx, relay.index, relay.gateway, d.stamp(relay.event))
}
