package host

import (
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func mountApproveForTest(t *testing.T, reg *cli.Registry) {
	t.Helper()
	st := authzState(t, nil, nil)
	sessions := newSessionTable(clitext.NewMessages(), nil, nil)
	approvals := testApprovals(t)
	if err := mountApproveFamily(reg, clitext.NewMessages(), fixedLanguage(i18n.English), st, approvals, consentOver(st, approvals), sessions, accessOver(t, st, sessions), nil); err != nil {
		t.Fatal(err)
	}
}
