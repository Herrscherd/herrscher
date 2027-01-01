package host

import (
	"context"
	"errors"
	"fmt"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/live"
)

func TestSessionPickRefusedByAnUnknownSessionReturnsTheChoiceRefusedNotice(t *testing.T) {
	sessionTab := idleTable()
	approvalTab := testApprovals(t, servedTo(sessionTab))

	cmd := sessionLeafFor(verbPick, sessionPickLeaf(testSessionLeafNames(), clitext.NewMessages(), fixedLanguage(i18n.English), nil, approvalTab, sessionTab))
	_, err := cmd.Run(context.Background(), command.Input{Args: map[string]string{paramName: "revue", "value": "no-such-choice"}})
	if !errors.Is(err, live.ErrNoPendingChoice) {
		t.Fatalf("err = %v, want live.ErrNoPendingChoice", err)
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
