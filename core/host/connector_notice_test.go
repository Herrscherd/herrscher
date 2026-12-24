package host

import (
	"context"
	"fmt"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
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
		post: func(_ context.Context, session string, notice contracts.Notice, _ *operatorPostLedger) (func(context.Context) bool, bool, error) {
			if posts != nil {
				*posts = append(*posts, session+" "+fmt.Sprint(notice.Code))
			}
			return func(context.Context) bool { return true }, posted, nil
		},
	})
	return slot
}

func TestNoticeGoesToTheFirstSessionThatReachesTheOperator(t *testing.T) {
	session, ok := operatorSession(operatorReaching("alpha", "beta"), []string{"alpha", "beta", "gamma"})
	if !ok || session != "alpha" {
		t.Fatalf("operatorSession = %q, %v, want alpha, true", session, ok)
	}
}

func TestNoticeReachesTheOperatorThroughTheFirstReachableSession(t *testing.T) {
	session, ok := operatorSession(operatorReaching("beta"), []string{"alpha", "beta", "gamma"})
	if !ok || session != "beta" {
		t.Fatalf("operatorSession = %q, %v, want beta, true", session, ok)
	}
}

func TestADeliveredNoticeIsPostedAndCountsAsDelivered(t *testing.T) {
	var posts []string
	verbs := &connectorVerbs{reminders: connectors.NewReminders(), hosts: clitext.NewMessages(), lang: func() i18n.Language { return i18n.English }}
	notice := contracts.OperatorNotice{ID: "notice-1", Key: "fake.notice.due"}
	posted, err := verbs.reminders.Deliver(context.Background(), verbs.noticeBoard(operatorPosting(&posts, true, "alpha"), []string{"alpha"}, nil), "family-b", notice)
	if err != nil || !posted {
		t.Fatalf("deliverNotice = %v, %v, want true once the operator post was made", posted, err)
	}
	if len(posts) != 1 || posts[0] != "alpha "+fmt.Sprint(contracts.CodeConnectorNotice) {
		t.Fatalf("posts = %v, want one connector notice to alpha", posts)
	}
}

func TestANoticeNotPostedIsNotDelivered(t *testing.T) {
	verbs := &connectorVerbs{reminders: connectors.NewReminders(), hosts: clitext.NewMessages(), lang: func() i18n.Language { return i18n.English }}
	notice := contracts.OperatorNotice{ID: "notice-1", Key: "fake.notice.due"}
	posted, err := verbs.reminders.Deliver(context.Background(), verbs.noticeBoard(operatorPosting(nil, false, "alpha"), []string{"alpha"}, nil), "family-b", notice)
	if err != nil || posted {
		t.Fatalf("deliverNotice = %v, %v, want false when the post did not land so the host retries it", posted, err)
	}
}

func TestNoticeIsHeldBackWhenNoSessionReachesTheOperator(t *testing.T) {
	if session, ok := operatorSession(operatorReaching(), []string{"alpha"}); ok {
		t.Fatalf("operatorSession = %q, true, want no session", session)
	}
}
