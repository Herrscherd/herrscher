package host

import (
	"io"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func mountApproveForTest(t *testing.T, reg *cli.Registry) {
	t.Helper()
	st := authzState(t, nil, nil)
	sessions := newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil)
	if err := mountApproveFamily(reg, newHostMessages(), clitext.NewMessages(), fixedLanguage(i18n.English), io.Discard, st, nil, newApprovalTableWithNoMountedLeaf(io.Discard), sessions, nil); err != nil {
		t.Fatal(err)
	}
}

func mountedRouteOf(reg *cli.Registry, cmd contracts.Cmd) commandRoute {
	return commandRouteOf(reg.Index(), cmd.Path, cmd.ReadOnly)
}
