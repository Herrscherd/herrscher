package host

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
)

func TestIssueUndeliveredNoticeCarriesTheCodeTheIssueAndTheRefusalCount(t *testing.T) {
	notice := issueUndeliveredNotice("Herrscherd/herrscher", 12, 3)
	if notice.Code != contracts.CodeIssueTaskUndelivered {
		t.Fatalf("code = %v, want CodeIssueTaskUndelivered", notice.Code)
	}
	if len(notice.Args) != 2 {
		t.Fatalf("args = %d, want the issue and the count", len(notice.Args))
	}
	issue, count := notice.Args[0], notice.Args[1]
	if issue.Name() != "Issue" || issue.Kind() != contracts.ArgText || issue.Value() != "Herrscherd/herrscher#12" {
		t.Fatalf("issue argument = %s %v %v, want the text Herrscherd/herrscher#12 named Issue", issue.Name(), issue.Kind(), issue.Value())
	}
	if count.Name() != "Count" || count.Kind() != contracts.ArgCount || count.Value() != 3 {
		t.Fatalf("count argument = %s %v %v, want the count 3 named Count", count.Name(), count.Kind(), count.Value())
	}
}

func TestIssueUndeliveredNoticeIsAcceptedByTheContractsRenderer(t *testing.T) {
	for _, failures := range []int{1, 3} {
		notice := issueUndeliveredNotice("Herrscherd/herrscher", 12, failures)
		if _, err := contracts.NewRenderer().Render(i18n.English, notice); err != nil {
			t.Fatalf("failures %d: the notice is refused: %v", failures, err)
		}
	}
}
