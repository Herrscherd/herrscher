package host

import (
	"fmt"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestTheRecentNoticesKeepTheLastTwoHundredInOrder(t *testing.T) {
	const bound = 200
	notices := &sessionNotices{}
	for index := range bound + 1 {
		notices.Announce(fmt.Sprintf("s%d", index), contracts.Notice{Code: contracts.CodeSessionPRMerged})
	}
	recent := notices.recentNotices()
	if len(recent) != bound {
		t.Fatalf("kept %d notices, want %d", len(recent), bound)
	}
	if recent[0].session != "s1" || recent[len(recent)-1].session != fmt.Sprintf("s%d", bound) {
		t.Fatalf("kept %q to %q, want s1 to s%d", recent[0].session, recent[len(recent)-1].session, bound)
	}
}

func TestAnEmptyNoticeListSaysNoAnnouncementIsRecent(t *testing.T) {
	text, err := noticeListing{}.RenderText(clitext.NewMessages(), i18n.English)
	if err != nil || text == "" {
		t.Fatalf("empty list renders %q, %v", text, err)
	}
}
