package host

import (
	"context"
	"fmt"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/operatorpost"
)

func operatorReaching(sessions ...string) *noticeSlot {
	return operatorPosting(nil, true, sessions...)
}

func operatorPosting(posts *[]string, posted bool, sessions ...string) *noticeSlot {
	reached := make(map[string]bool, len(sessions))
	for _, session := range sessions {
		reached[session] = true
	}
	slot := &noticeSlot{}
	slot.bindOperator(operatorChannel{
		reaches: func(session string) bool { return reached[session] },
		post: func(_ context.Context, session string, notice contracts.Notice, _ *operatorpost.Ledger) (func(context.Context) bool, bool, error) {
			if posts != nil {
				*posts = append(*posts, session+" "+fmt.Sprint(notice.Code))
			}
			return func(context.Context) bool { return true }, posted, nil
		},
	})
	return slot
}
