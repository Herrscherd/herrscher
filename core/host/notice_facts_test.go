package host

import (
	"fmt"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/ciloop"
)

func TestTheRedChecksNoticeNamesTheCheckAndItsCounts(t *testing.T) {
	notice := checksRedNotice("alpha", contracts.PullRequest{}, ciloop.Red{Check: "unit", Failed: 2, Total: 9, Counted: true})
	args := requireArgNames(t, notice, clitext.ParamName, clitext.ParamNumber, clitext.ParamCheck, clitext.ParamFailed, clitext.ParamTotal)
	if args[clitext.ParamCheck] != "unit" || args[clitext.ParamFailed] != "2" || args[clitext.ParamTotal] != "9" {
		t.Fatalf("args = %v, want the check unit with 2 failed of 9", args)
	}
}

func TestAnUncountedRedChecksNoticeLeavesTheCountsOut(t *testing.T) {
	notice := checksRedNotice("alpha", contracts.PullRequest{}, ciloop.Red{Check: "unit"})
	requireArgNames(t, notice, clitext.ParamName, clitext.ParamNumber, clitext.ParamCheck)
}

func TestTheRecentNoticesKeepTheLastTwoHundredInOrder(t *testing.T) {
	notices := &sessionNotices{}
	for index := range recentNoticeLimit + 1 {
		notices.Announce(fmt.Sprintf("s%d", index), contracts.Notice{Code: contracts.CodeSessionPRMerged})
	}
	recent := notices.recentNotices()
	if len(recent) != recentNoticeLimit {
		t.Fatalf("kept %d notices, want %d", len(recent), recentNoticeLimit)
	}
	if recent[0].session != "s1" || recent[len(recent)-1].session != fmt.Sprintf("s%d", recentNoticeLimit) {
		t.Fatalf("kept %q to %q, want s1 to s%d", recent[0].session, recent[len(recent)-1].session, recentNoticeLimit)
	}
}

func TestAnEmptyNoticeListSaysNoAnnouncementIsRecent(t *testing.T) {
	text, err := noticeListing{}.RenderText(clitext.NewMessages(), i18n.English)
	if err != nil || text == "" {
		t.Fatalf("empty list renders %q, %v", text, err)
	}
}
