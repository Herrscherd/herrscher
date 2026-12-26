package host

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/sessioncmd"
)

func mountSessionReads(t *testing.T, src sessionReadSource) *cli.Registry {
	t.Helper()
	if src.sessions == nil {
		src.sessions = newSessionTable(clitext.NewMessages(), nil, nil)
	}
	reads, err := sessionReadCommands(src)
	if err != nil {
		t.Fatal(err)
	}
	recorded, err := namedSessionLeaves(func(name func(string) contracts.Name) []contracts.Command {
		return sessioncmd.Reads(name, sessioncmd.ReadNeeds{})
	})
	if err != nil {
		t.Fatal(err)
	}
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := mountSessionFamily(reg, append(reads, recorded...)...); err != nil {
		t.Fatal(err)
	}
	return reg
}
