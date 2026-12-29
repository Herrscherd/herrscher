package compaction

import (
	"context"
	"errors"
	"slices"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/internal/redact"
)

// Failure is a compaction that failed. Event says why, Bare only says that it did. Notice is set when
// the failure has its own words, which a gateway shows instead of Event.
type Failure struct {
	Event  contracts.Event
	Bare   contracts.Event
	Notice *contracts.Notice
}

func (r *Runner) tellFailed(ctx context.Context, trigger contracts.CompactTrigger, err error) {
	payload := contracts.CompactionFailedEvent{Trigger: trigger}
	bare := contracts.Event{Body: payload}
	reason, known := knownReason(err)
	switch notice, worded := wordedNotice(err); {
	case worded:
		payload.Notice = &notice
	case known:
		payload.Reason = reason
	default:
		payload.Reason = contracts.CompactReasonUnknown
		r.needs.Log.Warn("compaction failed", "trigger", trigger.String(), "err", redact.Output([]byte(err.Error())))
	}
	r.needs.Voice.Fail(ctx, Failure{Event: contracts.Event{Body: payload}, Bare: bare, Notice: payload.Notice})
}

func wordedNotice(err error) (contracts.Notice, bool) {
	typed, ok := errors.AsType[contracts.NoticeError](err)
	if !ok || !deliverable(typed.Notice()) {
		return contracts.Notice{}, false
	}
	return typed.Notice(), true
}

func deliverable(notice contracts.Notice) bool {
	if !slices.Contains(contracts.Codes(), notice.Code) {
		return false
	}
	return !slices.ContainsFunc(i18n.Languages(), func(lang i18n.Language) bool {
		_, err := contracts.NewRenderer().Render(lang, notice)
		return err != nil
	})
}

func (r *Runner) tellDone(ctx context.Context, trigger contracts.CompactTrigger, result backend.CompactResult) {
	if !deliverable(result.Notice) {
		r.needs.Voice.Say(ctx, r.doneEvent(trigger, nil, measuredTokens(result)))
		if result.Note != "" {
			r.needs.Voice.Publish(contracts.Event{Body: contracts.StatusTextEvent{Text: result.Note}})
		}
		return
	}
	r.needs.Voice.Notify(ctx, result.Notice, func() contracts.Event {
		return r.doneEvent(trigger, &result.Notice, measuredTokens(result))
	})
	r.needs.Voice.Show(ctx, r.doneEvent(trigger, nil, measuredTokens(result)))
}

func (r *Runner) doneEvent(trigger contracts.CompactTrigger, notice *contracts.Notice, tokens int) contracts.Event {
	return contracts.Event{Body: contracts.CompactionDoneEvent{Trigger: trigger, Notice: notice, TokensAfter: tokens}}
}

func measuredTokens(result backend.CompactResult) int {
	if !result.TokensMeasured {
		return 0
	}
	return result.TokensAfter
}
