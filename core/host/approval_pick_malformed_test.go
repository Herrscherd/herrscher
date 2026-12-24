package host

import (
	"context"
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
)

func TestSessionPickRefusesAMalformedApprovalAnswer(t *testing.T) {
	sessionTab := newSessionTable(clitext.NewMessages(), nil, nil)
	approvalTab := testApprovals(t, servedTo(sessionTab))
	p := askAndWait(t, approvalTab, "alpha", approval.Request{Tool: "Bash"})

	for _, value := range []string{approvalPickPrefix + p.id, approvalPickPrefix + p.id + ":bogus", approvalPickPrefix} {
		cmd := sessionLeafFor(verbPick, sessionPickLeaf(testSessionLeafNames(), clitext.NewMessages(), fixedLanguage(i18n.English), nil, approvalTab, sessionTab))
		_, err := cmd.Run(context.Background(), contracts.Input{Args: map[string]string{paramName: "alpha", "value": value}})
		if !errors.Is(err, errApprovalPickMalformed) {
			t.Fatalf("value %q: err = %v, want errApprovalPickMalformed", value, err)
		}
		assertSettlement(t, p, false)
	}
}
