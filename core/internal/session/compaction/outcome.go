package compaction

import (
	"context"
	"errors"
	"slices"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/protocol"

	"github.com/Herrscherd/herrscher/core/eventwire"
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
	payload := eventwire.CompactionFailure{Trigger: trigger}
	bare := r.failedEvent(payload)
	reason, known := knownReason(err)
	switch notice, worded := wordedNotice(err); {
	case worded:
		payload.Notice = &notice
	case known:
		payload.Reason = reason
	default:
		payload.Reason = eventwire.CompactReasonUnknown
		r.needs.Log.Warn("compaction failed", "trigger", trigger.String(), "err", redact.Output([]byte(err.Error())))
	}
	r.needs.Voice.Fail(ctx, Failure{Event: r.failedEvent(payload), Bare: bare, Notice: payload.Notice})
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

func (r *Runner) failedEvent(payload eventwire.CompactionFailure) contracts.Event {
	value, err := protocol.EncodeCompactionFailure(payload)
	if err != nil {
		r.needs.Log.Warn("compaction failure not encoded", "err", err)
	}
	return contracts.Event{T: eventwire.EventCompactionFailed, Value: value}
}

func (r *Runner) tellDone(ctx context.Context, trigger contracts.CompactTrigger, result contracts.CompactResult) {
	done := r.doneEvent(trigger, nil, measuredTokens(result))
	if !deliverable(result.Notice) {
		done.Text = result.Note
		r.needs.Voice.Say(ctx, done)
		return
	}
	r.needs.Voice.Notify(ctx, result.Notice, func() contracts.Event {
		return r.doneEvent(trigger, &result.Notice, measuredTokens(result))
	})
	r.needs.Voice.Show(ctx, done)
}

func (r *Runner) doneEvent(trigger contracts.CompactTrigger, notice *contracts.Notice, tokens int) contracts.Event {
	value, err := protocol.EncodeCompactionDone(eventwire.CompactionDone{Trigger: trigger, Notice: notice})
	if err != nil {
		r.needs.Log.Warn("compaction done not encoded", "err", err)
	}
	return contracts.Event{T: eventwire.EventCompactionDone, Value: value, Tokens: tokens}
}

func measuredTokens(result contracts.CompactResult) int {
	if !result.TokensMeasured {
		return 0
	}
	return result.TokensAfter
}
