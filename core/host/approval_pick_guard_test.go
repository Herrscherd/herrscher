package host

import (
	"context"
	"errors"
	"io"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestSessionPickRefusesAnotherSessionsApproval(t *testing.T) {
	approvalTab := newApprovalTable(io.Discard)
	sessionTab := newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil)
	p := newTestPendingApproval("alpha")
	release := registerTestApproval(t, approvalTab, p)
	defer release()

	cmd := sessionPickVerb(clitext.NewMessages(), fixedLanguage(i18n.English), nil, approvalTab, sessionTab)
	_, err := cmd.Run(context.Background(), contracts.Input{Args: map[string]string{paramName: "beta", "value": approvalPickPrefix + p.id + ":allow"}})
	if !errors.Is(err, errApprovalNotOwned) {
		t.Fatalf("err = %v, want errApprovalNotOwned", err)
	}
	assertSettlement(t, p, false)
}
