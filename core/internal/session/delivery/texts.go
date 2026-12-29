package delivery

import (
	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/timeline"
)

func heldLossEvent(count int) contracts.Event {
	return countEvent(contracts.CodeHeldNoticesLost, count)
}

func undeliveredEvent(count int) contracts.Event {
	return countEvent(contracts.CodeNoticesUndelivered, count)
}

func countEvent(code contracts.Code, count int) contracts.Event {
	return contracts.Event{Body: contracts.StatusNoticeEvent{Notice: contracts.Notice{Code: code, Args: []contracts.Arg{contracts.Count(count)}}}}
}

func displaysOrApplies(event contracts.Event) bool {
	_, carried := timeline.NoticeOf(event.Body)
	return timeline.TextOf(event.Body) != "" || carried || timeline.ProjectOf(event.Body) != ""
}

func lostTexts(event contracts.Event) int {
	if !displaysOrApplies(event) {
		return 0
	}
	notice, carried := timeline.NoticeOf(event.Body)
	if !carried || (notice.Code != contracts.CodeHeldNoticesLost && notice.Code != contracts.CodeNoticesUndelivered) {
		return 1
	}
	for _, arg := range notice.Args {
		if count, ok := arg.Value().(int); ok && arg.Kind() == contracts.ArgCount {
			return count
		}
	}
	return 1
}

func stateOnly(event contracts.Event) (contracts.Event, bool) {
	if event.Body.Type() == contracts.EventStatus {
		return contracts.Event{}, false
	}
	body, carries := withoutText(event.Body)
	if !carries {
		return contracts.Event{}, false
	}
	event.Body = body
	return event, true
}

func withoutText(body contracts.EventBody) (contracts.EventBody, bool) {
	switch typed := body.(type) {
	case contracts.NoticeEvent:
		return nil, false
	case contracts.ChunkEvent:
		typed.Text = ""
		return typed, true
	case contracts.ThinkingEvent:
		typed.Text = ""
		return typed, true
	case contracts.ReplyEvent:
		typed.Text = ""
		return typed, true
	case contracts.AbandonedEvent:
		typed.Text = ""
		return typed, true
	case contracts.ClosedEvent:
		typed.Text = ""
		return typed, true
	case contracts.HumanEvent:
		typed.Text = ""
		return typed, true
	case contracts.InputEvent:
		typed.Text = ""
		return typed, true
	case contracts.CompactProgressEvent:
		typed.Line = ""
		return typed, true
	case contracts.CompactErrorEvent:
		typed.Text = ""
		return typed, true
	case contracts.HistoryEvent:
		typed.Text = ""
		return typed, true
	case contracts.HistoryPruneEvent:
		typed.Text = ""
		return typed, true
	case contracts.HistoryPrunedEvent:
		typed.Text = ""
		return typed, true
	case contracts.HistoryErrorEvent:
		typed.Text = ""
		return typed, true
	case contracts.ProjectEvent:
		typed.Notice = nil
		return typed, true
	case contracts.CompactionDoneEvent:
		typed.Notice = nil
		return typed, true
	case contracts.CompactionFailedEvent:
		typed.Notice = nil
		return typed, true
	case contracts.CompactResultEvent:
		typed.Notice = nil
		return typed, true
	}
	return body, true
}
