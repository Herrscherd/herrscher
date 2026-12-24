package host

import (
	"context"
	"errors"
	"fmt"
	"io"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestSessionPickRefusedByAnUnknownSessionReturnsTheChoiceRefusedNotice(t *testing.T) {
	approvalTab := newApprovalTableWithNoMountedLeaf(io.Discard)
	sessionTab := newSessionTable(clitext.NewMessages(), clitext.NewMessages(), nil, nil)

	cmd := sessionLeafFor(verbPick, sessionPickLeaf(testSessionLeafNames(), clitext.NewMessages(), fixedLanguage(i18n.English), nil, approvalTab, sessionTab))
	_, err := cmd.Run(context.Background(), contracts.Input{Args: map[string]string{paramName: "revue", "value": "no-such-choice"}})
	if !errors.Is(err, errNoPendingChoice) {
		t.Fatalf("err = %v, want errNoPendingChoice", err)
	}
	noticed, ok := errors.AsType[contracts.NoticeError](err)
	if !ok {
		t.Fatalf("err = %v carries no notice", err)
	}
	notice := noticed.Notice()
	if notice.Code != contracts.CodeChoiceRefused {
		t.Fatalf("code = %s, want %s", notice.Code.Key(), contracts.CodeChoiceRefused.Key())
	}
	if got, want := fmt.Sprint(describeNoticeArgs(notice.Args)), fmt.Sprint([]string{"Name/1=revue"}); got != want {
		t.Fatalf("args = %s, want %s", got, want)
	}
}
