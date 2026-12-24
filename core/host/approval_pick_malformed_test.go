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

func TestSessionPickRefusesAMalformedApprovalAnswer(t *testing.T) {
	approvalTab := newApprovalTableWithNoMountedLeaf(io.Discard)
	sessionTab := newSessionTable(clitext.NewMessages(), clitext.NewMessages(), nil, nil)
	p := newTestPendingApproval("alpha")
	release := registerTestApproval(t, approvalTab, p)
	defer release()

	for _, value := range []string{approvalPickPrefix + p.id, approvalPickPrefix + p.id + ":bogus", approvalPickPrefix} {
		cmd := sessionLeafFor(verbPick, sessionPickLeaf(testSessionLeafNames(), clitext.NewMessages(), fixedLanguage(i18n.English), nil, approvalTab, sessionTab))
		_, err := cmd.Run(context.Background(), contracts.Input{Args: map[string]string{paramName: "alpha", "value": value}})
		if !errors.Is(err, errApprovalPickMalformed) {
			t.Fatalf("value %q: err = %v, want errApprovalPickMalformed", value, err)
		}
		assertSettlement(t, p, false)
	}
}
