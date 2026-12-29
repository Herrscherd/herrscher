package turn

import (
	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/timeline"
)

func bodyAs[T contracts.EventBody](event contracts.Event) T {
	body, _ := event.Body.(T)
	return body
}

func textOf(event contracts.Event) string {
	return timeline.TextOf(event.Body)
}

func noticeOf(event contracts.Event) (contracts.Notice, bool) {
	return timeline.NoticeOf(event.Body)
}
