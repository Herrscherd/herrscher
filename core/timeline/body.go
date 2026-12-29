package timeline

import contracts "github.com/Herrscherd/herrscher-contracts"

// TextOf is the text a body carries for the screen, empty when it carries none.
func TextOf(body contracts.EventBody) string {
	switch body := body.(type) {
	case contracts.ChunkEvent:
		return body.Text
	case contracts.ThinkingEvent:
		return body.Text
	case contracts.StatusTextEvent:
		return body.Text
	case contracts.StatusToolEvent:
		return body.Text
	case contracts.ReplyEvent:
		return body.Text
	case contracts.AbandonedEvent:
		return body.Text
	case contracts.ClosedEvent:
		return body.Text
	case contracts.HumanEvent:
		return body.Text
	case contracts.InputEvent:
		return body.Text
	case contracts.CompactProgressEvent:
		return body.Line
	case contracts.CompactErrorEvent:
		return body.Text
	case contracts.HistoryEvent:
		return body.Text
	case contracts.HistoryPruneEvent:
		return body.Text
	case contracts.HistoryPrunedEvent:
		return body.Text
	case contracts.HistoryErrorEvent:
		return body.Text
	}
	return ""
}

// NoticeOf is the notice a body carries, and false when it carries none.
func NoticeOf(body contracts.EventBody) (contracts.Notice, bool) {
	switch body := body.(type) {
	case contracts.StatusNoticeEvent:
		return body.Notice, true
	case contracts.NoticeEvent:
		return body.Notice, true
	case contracts.ProjectEvent:
		return derefNotice(body.Notice)
	case contracts.CompactionDoneEvent:
		return derefNotice(body.Notice)
	case contracts.CompactionFailedEvent:
		return derefNotice(body.Notice)
	case contracts.CompactResultEvent:
		return derefNotice(body.Notice)
	}
	return contracts.Notice{}, false
}

func derefNotice(notice *contracts.Notice) (contracts.Notice, bool) {
	if notice == nil {
		return contracts.Notice{}, false
	}
	return *notice, true
}

// ProjectOf is the project a body announces, empty when it announces none.
func ProjectOf(body contracts.EventBody) string {
	switch body := body.(type) {
	case contracts.ProjectEvent:
		return body.Project
	case contracts.ReplyEvent:
		return body.Project
	}
	return ""
}

// ToolCallOf is the tool call a body reports, and false when it reports none.
func ToolCallOf(body contracts.EventBody) (contracts.ToolCall, bool) {
	switch body := body.(type) {
	case contracts.StatusToolEvent:
		return body.ToolCall, true
	case contracts.ToolDoneEvent:
		return body.ToolCall, true
	}
	return contracts.ToolCall{}, false
}
