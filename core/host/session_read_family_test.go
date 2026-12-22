package host

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/manager"
)

func mountSessionReads(t *testing.T, src sessionReadSource) *cli.Registry {
	t.Helper()
	reads, err := sessionReadCommands(src)
	if err != nil {
		t.Fatal(err)
	}
	managerReads, err := (&manager.Handler{}).SessionReadLeaves()
	if err != nil {
		t.Fatal(err)
	}
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := mountSessionFamily(reg, append(reads, managerReads...)...); err != nil {
		t.Fatal(err)
	}
	return reg
}
