package host

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpcmd"
)

func productionRegistry(t *testing.T) *cli.Registry {
	t.Helper()
	options := Options{Runtime: testRuntime(t), StatePath: t.TempDir() + "/s.json", DefaultCmd: "banyan", Language: i18n.English, Warnings: io.Discard}
	reg, err := NewRegistry(t.Context(), clitext.NewMessages(), nil, options)
	if err != nil {
		t.Fatalf("the production registry refused to start: %v", err)
	}
	return reg
}

type mountedCommand struct {
	command.Facts

	reg *cli.Registry
}

func (c mountedCommand) Run(ctx context.Context, input command.Input) (contracts.Result, error) {
	return c.reg.Run(ctx, c.Path, input)
}

func mountedLeaf(t *testing.T, reg *cli.Registry, path []string) mountedCommand {
	t.Helper()
	facts, ok := reg.Index().Mounted(path)
	if !ok {
		t.Fatalf("%v is not mounted", path)
	}
	return mountedCommand{Facts: facts, reg: reg}
}

func mountedCommandsBy(reg *cli.Registry, name func(path []string) string) map[string]mountedCommand {
	leaves := reg.Index().Leaves()
	commands := make(map[string]mountedCommand, len(leaves))
	for index := range leaves {
		commands[name(leaves[index].Path)] = mountedCommand{Facts: leaves[index], reg: reg}
	}
	return commands
}

func spacedPath(path []string) string {
	return strings.Join(path, " ")
}

func mountedFamilies(reg *cli.Registry) map[string]bool {
	families := make(map[string]bool)
	for _, declared := range reg.Index().Verbs() {
		families[declared.Path[0]] = true
	}
	return families
}

type leafRoute struct {
	daemon      command.Daemon
	stateLocked bool
	writes      bool
}

func mountedRoute(t *testing.T, reg *cli.Registry, path []string) leafRoute {
	t.Helper()
	leaf := mountedLeaf(t, reg, path)
	return leafRoute{daemon: leaf.Daemon, stateLocked: leaf.StateLocked, writes: leaf.Effect != contracts.EffectRead}
}

func TestADeclaredUnreconciledLeafSkipsTheReconciliationAndAnOrdinaryLeafDoesNot(t *testing.T) {
	h := testHub(t, hubNeeds{reg: productionRegistry(t)})
	if h.reconciles([]string{mcpcmd.FamilyName, "weight", "--agent", "scout"}) {
		t.Fatal("mcp weight reconciles, but it is declared unreconciled")
	}
	for _, args := range [][]string{
		{nsSession, verbSeed, "--name", "s1"},
		{nsSession, "fork", "--name", "s1"},
		{nsSession, "handoff", "--name", "s1"},
		{nsSession, "seal"},
	} {
		if h.reconciles(args) {
			t.Fatalf("%v reconciles, but it is declared unreconciled", args)
		}
	}
	for args, want := range map[string]time.Duration{
		nsSession + " " + verbSeed: oneShotLimit,
		nsSession + " fork":        sessionSpawnLimit,
		nsSession + " handoff":     handoffLimit,
		nsSession + " seal":        sessionMergeLimit,
	} {
		if got := h.reg.DeclaredBound(strings.Fields(args)); got != want {
			t.Fatalf("%s bound = %v, want its declared %v", args, got, want)
		}
	}
	if !h.reconciles([]string{"whoami"}) {
		t.Fatal("whoami does not reconcile, but an ordinary mounted leaf must")
	}
}
