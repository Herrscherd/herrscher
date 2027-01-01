package plugincmd

import (
	"errors"
	"maps"
	"slices"
	"strings"

	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/cli"
)

// Needs is what Mount adds to the tree of commands: the commands Collect read from the gateways, and the memory commands
// of the installed plugins, which borrow the memory through Lend. The families the hosted connectors hold stay theirs.
type Needs struct {
	Gateways          Collected
	Plugins           []plugin.Plugin
	Lend              plugin.MemoryLender
	ConnectorFamilies []string
}

// Mount adds the commands of the plugins to reg and returns one refusal per plugin left out, refusals of Collect first.
// A plugin is left out whole, and never prevents the others nor herrscher itself from starting.
func Mount(reg *cli.Registry, needs Needs) []error {
	refused := slices.Clone(needs.Gateways.Refused)
	refused = append(refused, mountMemoryCommands(reg, needs.Plugins, needs.Lend)...)
	families, claimed := setAside(needs.Gateways.Families, needs.ConnectorFamilies)
	refused = append(refused, claimed...)
	return append(refused, mountFamilies(reg, families)...)
}

func mountMemoryCommands(reg *cli.Registry, plugins []plugin.Plugin, lend plugin.MemoryLender) []error {
	admit := admitOpenFamilies(reg.Index().OpenFamilies())
	var refused []error
	for index := range plugins {
		if plugins[index].MemoryCommands == nil {
			continue
		}
		kind := plugins[index].Manifest.Kind
		families, err := plugins[index].MemoryCommands(lend)
		if err != nil {
			refused = append(refused, &RefusedError{Kind: kind, Reason: err})
			continue
		}
		if err := reg.MountAll(command.PluginRoot(), treeNodes(families), admit); err != nil {
			refused = append(refused, refusalOf(kind, err))
		}
	}
	return refused
}

func admitOpenFamilies(open map[string]bool) func(path []string) error {
	families := slices.Sorted(maps.Keys(open))
	return func(path []string) error {
		if open[path[0]] {
			return nil
		}
		return &MemoryFamilyError{Path: strings.Join(path, " "), Families: families}
	}
}

func treeNodes(families []command.FamilyNode) []command.TreeNode {
	nodes := make([]command.TreeNode, 0, len(families))
	for index := range families {
		nodes = append(nodes, families[index])
	}
	return nodes
}

func setAside(families []Family, connectorFamilies []string) ([]Family, []error) {
	var kept []Family
	var refused []error
	for index := range families {
		if slices.Contains(connectorFamilies, families[index].Kind) {
			refused = append(refused, &KindClaimedError{Kind: families[index].Kind})
			continue
		}
		kept = append(kept, families[index])
	}
	return kept, refused
}

func mountFamilies(reg *cli.Registry, families []Family) []error {
	var refused []error
	for index := range families {
		if err := reg.Mount(command.PluginRoot(), families[index].Node); err != nil {
			refused = append(refused, refusalOf(families[index].Kind, err))
		}
	}
	return refused
}

func refusalOf(kind string, err error) error {
	if _, closed := errors.AsType[*MemoryFamilyError](err); closed {
		return err
	}
	if errors.Is(err, command.ErrPluginFamily) {
		return &KindReservedError{Kind: kind}
	}
	return &RefusedError{Kind: kind, Reason: err}
}
