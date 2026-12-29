package bridge

import (
	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/timeline"
)

func bodyAs[T contracts.EventBody](event contracts.Event) T {
	body, isBody := event.Body.(T)
	if !isBody {
		var zero T
		return zero
	}
	return body
}

func isDone(event contracts.Event) bool {
	_, isReply := event.Body.(contracts.ReplyEvent)
	return isReply
}

func textOf(event contracts.Event) string {
	return timeline.TextOf(event.Body)
}

func spendOf(event contracts.Event) contracts.Spend {
	spend, _ := timeline.SpendOf(event.Body)
	return spend
}

func toolCallOf(event contracts.Event) contracts.ToolCall {
	call, _ := timeline.ToolCallOf(event.Body)
	return call
}

func hasToolCall(event contracts.Event) bool {
	_, has := timeline.ToolCallOf(event.Body)
	return has
}
