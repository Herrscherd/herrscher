package host

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/memory"
	"github.com/Herrscherd/herrscher/core/internal/memory/memorycmd"
	"github.com/Herrscherd/herrscher/core/internal/memory/recallfile"
	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/accessview"
	"github.com/Herrscherd/herrscher/core/memorylink"
)

func mountMemoryFamily(reg *cli.Registry, messages *clitext.Messages, lang languageSource, store *state.State, source memorylink.Source) error {
	ledger := recallfile.Beside(statePathOf(store))
	return memorycmd.Mount(reg, memorycmd.Needs{
		Messages:   messages,
		Language:   lang,
		Lend:       memorylink.Lend(source),
		MayRead:    sessionMemoryGate(store, projects.RoleRead),
		MayWrite:   sessionMemoryGate(store, projects.RoleWrite),
		Shelf:      memory.NewShelf(recallNeeds(ledger, slog.Default())),
		LedgerPath: ledger.Path(),
	})
}

func sessionMemoryGate(store *state.State, required projects.Role) func(context.Context) error {
	return func(ctx context.Context) error {
		return requireSessionMemoryRole(store, authz.PrincipalFrom(ctx), required)
	}
}

func requireSessionMemoryRole(store *state.State, principal authz.Principal, required projects.Role) error {
	if store == nil {
		return nil
	}
	actor, err := accessview.Of(store).Actor(principal)
	if err != nil {
		return err
	}
	if principal.Session == "" {
		return actor.RequireLinked()
	}
	return projects.RoleFault(store.RequireSessionMemoryRole(principal.Session, actor, required))
}

func mountPluginMemoryCommands(reg *cli.Registry, messages *clitext.Messages, plugins []contracts.Plugin, source memorylink.Source) error {
	open := reg.Index().OpenFamilies()
	families := strings.Join(slices.Sorted(maps.Keys(open)), ", ")
	lend := memorylink.Lend(source)
	admit := func(path []string) error {
		if open[path[0]] {
			return nil
		}
		return &pluginMemoryFamilyError{messages: messages, Path: strings.Join(path, " "), Families: families}
	}
	var refused []error
	for index := range plugins {
		if plugins[index].MemoryCommands == nil {
			continue
		}
		kind := plugins[index].Manifest.Kind
		nodes, err := plugins[index].MemoryCommands(lend)
		if err != nil {
			refused = append(refused, &pluginRefusedError{Kind: kind, Reason: err})
			continue
		}
		if err := reg.MountAll(contracts.PluginRoot(), familyTreeNodes(nodes), admit); err != nil {
			refused = append(refused, pluginMountRefusal(messages, kind, err))
		}
	}
	return errors.Join(refused...)
}

func familyTreeNodes(families []contracts.FamilyNode) []contracts.TreeNode {
	nodes := make([]contracts.TreeNode, 0, len(families))
	for index := range families {
		nodes = append(nodes, families[index])
	}
	return nodes
}
