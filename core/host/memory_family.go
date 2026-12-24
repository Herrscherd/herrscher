package host

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/memory"
	"github.com/Herrscherd/herrscher/core/internal/memory/memorycmd"
	"github.com/Herrscherd/herrscher/core/internal/memory/recallfile"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func mountMemoryFamily(reg *cli.Registry, messages *clitext.Messages, lang languageSource, store *state.State) error {
	ledger := recallfile.Beside(statePathOf(store))
	return memorycmd.Mount(reg, memorycmd.Needs{
		Messages:   messages,
		Language:   lang,
		Lend:       lendFirstMemory(messages),
		MayRead:    sessionMemoryGate(store, state.ProjectRoleRead),
		MayWrite:   sessionMemoryGate(store, state.ProjectRoleWrite),
		Shelf:      memory.NewShelf(memory.Needs{Ledger: ledger, Now: time.Now, Log: slog.Default().With("path", ledger.Path())}),
		LedgerPath: ledger.Path(),
	})
}

func sessionMemoryGate(store *state.State, required state.ProjectRole) func(context.Context) error {
	return func(ctx context.Context) error {
		return requireSessionMemoryRole(store, authz.PrincipalFrom(ctx), required)
	}
}

func lendFirstMemory(messages *clitext.Messages) contracts.MemoryLender {
	return func(ctx context.Context, use func(contracts.Memory) (contracts.Result, error)) (contracts.Result, error) {
		return withFirstMemory(ctx, messages, use)
	}
}

func requireSessionMemoryRole(store *state.State, principal authz.Principal, required state.ProjectRole) error {
	if store == nil {
		return nil
	}
	actor, err := actorOfPrincipal(store, principal)
	if err != nil {
		return err
	}
	if principal.Session == "" {
		return actor.RequireLinked()
	}
	return projectRoleFault(store.RequireSessionMemoryRole(principal.Session, actor, required))
}

func withFirstMemory(ctx context.Context, messages *clitext.Messages, run func(contracts.Memory) (contracts.Result, error)) (contracts.Result, error) {
	mem, err := buildFirstMemory(ctx, messages)
	if err != nil {
		return contracts.Result{}, err
	}
	defer obs.CloseRead(mem)
	return run(mem)
}

func mountPluginMemoryCommands(reg *cli.Registry, messages *clitext.Messages, plugins []contracts.Plugin) error {
	open := reg.Index().OpenFamilies()
	families := strings.Join(slices.Sorted(maps.Keys(open)), ", ")
	lend := lendFirstMemory(messages)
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
