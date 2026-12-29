package ciloop

import (
	"fmt"
	"maps"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func requireRedNotice(t *testing.T, red Red, want map[string]string) {
	t.Helper()
	notice := red.Notice("alpha", forge.PullRequest{})
	if notice.Code != contracts.CodeSessionChecksRed {
		t.Fatalf("code = %v, want the red checks", notice.Code)
	}
	args := make(map[string]string, len(notice.Args))
	for _, arg := range notice.Args {
		args[arg.Name()] = fmt.Sprint(arg.Value())
	}
	if !maps.Equal(args, want) {
		t.Fatalf("args = %v, want exactly %v", args, want)
	}
}

func TestTheRedChecksNoticeNamesTheCheckAndItsCounts(t *testing.T) {
	requireRedNotice(t, Red{Check: "unit", Failed: 2, Total: 9, Counted: true}, map[string]string{
		clitext.ParamName: "alpha", clitext.ParamNumber: "0", clitext.ParamCheck: "unit", clitext.ParamFailed: "2", clitext.ParamTotal: "9",
	})
}

func TestAnUncountedRedChecksNoticeLeavesTheCountsOut(t *testing.T) {
	requireRedNotice(t, Red{Check: "unit"}, map[string]string{
		clitext.ParamName: "alpha", clitext.ParamNumber: "0", clitext.ParamCheck: "unit",
	})
}

func TestTheRedChecksNoticeShowsTheControlCharactersOfACheckName(t *testing.T) {
	requireRedNotice(t, Red{Check: "unit\x1b[2J"}, map[string]string{
		clitext.ParamName: "alpha", clitext.ParamNumber: "0", clitext.ParamCheck: `unit\x1b[2J`,
	})
}
