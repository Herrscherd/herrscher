package host

import (
	"io"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func mountApproveForTest(t *testing.T, reg *cli.Registry) {
	t.Helper()
	st := authzState(t, nil, nil)
	sessions := newSessionTable(clitext.NewMessages(), clitext.NewMessages(), nil, nil)
	if err := mountApproveFamily(reg, clitext.NewMessages(), clitext.NewMessages(), fixedLanguage(i18n.English), io.Discard, st, nil, newApprovalTableWithNoMountedLeaf(io.Discard), sessions, nil); err != nil {
		t.Fatal(err)
	}
}
