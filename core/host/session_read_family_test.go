package host

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/sessioncmd"
)

func mountSessionReads(t *testing.T, src sessionReadSource) *cli.Registry {
	t.Helper()
	reads, err := sessionReadCommands(src)
	if err != nil {
		t.Fatal(err)
	}
	recorded, err := recordedSessionReads(sessioncmd.ReadNeeds{})
	if err != nil {
		t.Fatal(err)
	}
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := mountSessionFamily(reg, append(reads, recorded...)...); err != nil {
		t.Fatal(err)
	}
	return reg
}
