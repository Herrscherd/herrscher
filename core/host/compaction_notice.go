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
	"github.com/Herrscherd/herrscher/core/internal/redact"
	"github.com/Herrscherd/herrscher/core/internal/session/audience"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
)

func (d *sessionDriver) failCompaction(ctx context.Context, trigger contracts.CompactTrigger, err error) {
	event := d.compactionFailure(trigger, err)
	d.tapEvent(d.stamp(event))
	if d.saidElsewhere {
		return
	}
	notice, queueable := d.renderableNotice(err)
	for _, room := range d.audience.Rooms(audience.Stream) {
		if d.quiet.Active() {
			d.delivery.Emit(ctx, room, d.quietFailure(trigger))
			continue
		}
		if queueable && d.delivery.Offer(ctx, room, notice, d.failedFallback(trigger, notice)) {
			d.delivery.Emit(ctx, room, d.quietFailure(trigger))
			continue
		}
		d.delivery.Emit(ctx, room, event)
	}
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
	d.delivery.Notify(ctx, result.Notice, d.compactedFallback(trigger, result.Notice, tokens))
	d.fanOut(ctx, d.compactionDone(trigger, nil, "", tokens))
}

func isKnownNotice(notice contracts.Notice) bool {
	return slices.Contains(contracts.Codes(), notice.Code)
}

func (d *sessionDriver) notifyBackendNotice(ctx context.Context, event contracts.Event) {
	code, err := strconv.ParseUint(event.Value, 10, 16)
	if err != nil {
		d.noticeLog.Warn("backend notice dropped, its code is not a number", keySession, d.name, "value", event.Value)
		return
	}
	d.delivery.Notify(ctx, contracts.Notice{Code: contracts.Code(code)}, nil)
	d.tapEvent(d.stamp(event))
}

func (d *sessionDriver) tellLanguage() i18n.Language {
	if lang := d.textLanguage()(); lang != 0 {
		return lang
	}
	return i18n.English
}
