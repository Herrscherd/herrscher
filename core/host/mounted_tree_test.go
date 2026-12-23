package host

import (
	"io"
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func productionRegistry(t *testing.T) *cli.Registry {
	t.Helper()
	options := Options{Runtime: testRuntime(t), StatePath: t.TempDir() + "/s.json", DefaultCmd: "banyan", Language: i18n.English, Warnings: io.Discard}
	reg, err := NewRegistry(t.Context(), clitext.NewMessages(), NewMessages(), nil, options)
	if err != nil {
		t.Fatalf("the production registry refused to start: %v", err)
	}
	return reg
}

func mountedLeaf(t *testing.T, reg *cli.Registry, path []string) contracts.Cmd {
	t.Helper()
	commands := reg.Commands()
	for index := range commands {
		if slices.Equal(commands[index].Path, path) {
			return commands[index]
		}
	}
	t.Fatalf("%v is not mounted", path)
	return contracts.Cmd{}
}

func TestADeclaredUnreconciledLeafSkipsTheReconciliationAndAnOrdinaryLeafDoesNot(t *testing.T) {
	h := &hub{reg: productionRegistry(t)}
	if h.reconciles([]string{nsMCP, verbWeight, "--agent", "scout"}) {
		t.Fatal("mcp weight reconciles, but it is declared unreconciled")
	}
	if h.reconciles([]string{nsSession, verbSeed, "--name", "s1"}) {
		t.Fatal("session seed reconciles, but it is declared unreconciled")
	}
	if !h.reconciles([]string{"whoami"}) {
		t.Fatal("whoami does not reconcile, but an ordinary mounted leaf must")
	}
}
