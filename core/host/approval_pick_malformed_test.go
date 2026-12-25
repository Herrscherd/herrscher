package host

import (
	"context"
	"errors"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvalview"
)

func TestSessionPickRefusesAMalformedApprovalAnswer(t *testing.T) {
	sessionTab := newSessionTable(clitext.NewMessages(), nil, nil)
	approvalTab := testApprovals(t, servedTo(sessionTab))
	p := askAndWait(t, approvalTab, "alpha", approval.Request{Tool: "Bash"})

	for _, value := range malformedPicks(p.id) {
		cmd := sessionLeafFor(verbPick, sessionPickLeaf(testSessionLeafNames(), clitext.NewMessages(), fixedLanguage(i18n.English), nil, approvalTab, sessionTab))
		_, err := cmd.Run(context.Background(), contracts.Input{Args: map[string]string{paramName: "alpha", "value": value}})
		if !errors.Is(err, approvalview.ErrPickMalformed) {
			t.Fatalf("value %q: err = %v, want approvalview.ErrPickMalformed", value, err)
		}
		assertSettlement(t, p, false)
	}
}

func malformedPicks(id string) []string {
	withoutScope := strings.TrimSuffix(approvalview.Pick(id, approvaldesk.Once), ":allow")
	return []string{withoutScope, withoutScope + ":bogus", strings.TrimSuffix(withoutScope, id)}
}
