package host

import (
	"context"
	"testing"
)

func operatorReaching(sessions ...string) *noticeSlot {
	reached := make(map[string]bool, len(sessions))
	for _, session := range sessions {
		reached[session] = true
	}
	slot := &noticeSlot{}
	slot.bindOperator(operatorChannel{
		reaches: func(session string) bool { return reached[session] },
		post: func(context.Context, string, string, map[string]any, *operatorPostLedger) (func(context.Context) bool, bool, error) {
			return nil, false, nil
		},
	})
	return slot
}

func TestNoticeGoesToTheFirstSessionThatReachesTheOperator(t *testing.T) {
	session, ok := operatorSession(operatorReaching("beta"), []string{"alpha", "beta", "gamma"})
	if !ok || session != "beta" {
		t.Fatalf("operatorSession = %q, %v, want beta, true", session, ok)
	}
}

func TestNoticeIsHeldBackWhenNoSessionReachesTheOperator(t *testing.T) {
	if session, ok := operatorSession(operatorReaching(), []string{"alpha"}); ok {
		t.Fatalf("operatorSession = %q, true, want no session", session)
	}
}
