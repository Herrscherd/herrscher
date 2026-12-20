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

func mountedRouteOf(reg *cli.Registry, cmd contracts.Cmd) commandRoute {
	return commandRouteOf(reg.Index(), cmd.Path, cmd.ReadOnly)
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

func TestOnlyMCPWeightAndApproveAskSkipTheReconciliationAmongTheMountedLeaves(t *testing.T) {
	reg := productionRegistry(t)
	unreconciled := [][]string{{nsMCP, verbWeight}, {nsApprove, "ask"}, {nsApprove, verbAllow}, {nsApprove, verbDeny}}
	mounted := 0
	for _, cmd := range reg.Commands() {
		facts, ok := reg.Index().Mounted(cmd.Path)
		if !ok {
			continue
		}
		mounted++
		skips := slices.ContainsFunc(unreconciled, func(path []string) bool { return slices.Equal(cmd.Path, path) })
		if want := !skips; facts.Reconciled != want {
			t.Errorf("%v reconciles = %v, want %v: only mcp weight and the approve answers and ask skip the dispatch lock and the reconciliation", cmd.Path, facts.Reconciled, want)
		}
	}
	if mounted == 0 {
		t.Fatal("no mounted leaf in the production registry, the test proves nothing")
	}
}
