// Package vaultcmd declares the vault commands: it reads their arguments, changes or reads the vault, and renders what comes out of it.
package vaultcmd

import (
	"context"
	"errors"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/vault"
)

// FamilyName is the word every vault command starts with.
const FamilyName = "vault"

const (
	verbSet     = "set"
	verbRemove  = "rm"
	verbRotate  = "rotate"
	verbList    = "list"
	paramName   = "name"
	paramType   = "type"
	defaultType = "secret"
	resource    = contracts.Resource(FamilyName)
)

type commands struct {
	keeper  Keeper
	console Console
}

// Family returns the vault commands over keeper, which read the value of a secret from console.
func Family(keeper Keeper, console Console) (contracts.FamilyNode, error) {
	verbs := commands{keeper: keeper, console: console}
	var failures []error
	name := func(text string) contracts.Name { return cli.TreeName(text, &failures) }
	node := contracts.Family(
		name(FamilyName), contracts.RoleOwner,
		contracts.Leaf(name(verbSet), contracts.EffectAdmin, verbs.setRun).HumanDecides(cli.AlwaysHuman).Access(resource).
			Param(paramName, clitext.CmdParamVaultName, true).
			ValueParam(paramType, clitext.CmdParamVaultType, false),
		contracts.Leaf(name(verbRemove), contracts.EffectAdmin, verbs.removeRun).HumanDecides(cli.AlwaysHuman).Access(resource).
			Param(paramName, clitext.CmdParamVaultName, true),
		contracts.Leaf(name(verbRotate), contracts.EffectAdmin, verbs.rotateRun).HumanDecides(cli.AlwaysHuman).Access(resource),
		contracts.Leaf(name(verbList), contracts.EffectRead, verbs.listRun),
		exportLeaf(name(VerbExport), verbs.exportRun),
	).Sessions(contracts.SessionNever).Stewards(contracts.SessionNever)
	if len(failures) > 0 {
		return contracts.FamilyNode{}, errors.Join(failures...)
	}
	return node, nil
}

func (c commands) setRun(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	name := strings.TrimSpace(input.Get(paramName))
	kind := strings.TrimSpace(input.Get(paramType))
	if kind == "" {
		kind = defaultType
	}
	value, err := c.console.Read(c.keeper.Messages, c.keeper.Language())
	if err != nil {
		return contracts.Result{}, err
	}
	return cli.Data(c.keeper.Edit(ctx, true, func(opened *vault.Editor) (string, error) {
		if err := opened.Set(name, kind, value); err != nil {
			return "", err
		}
		return c.keeper.Reply(clitext.HostVaultSet, clitext.Params{clitext.ParamName: name}, opened.Home())
	}))
}

func (c commands) removeRun(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	name := strings.TrimSpace(input.Get(paramName))
	return cli.Data(c.keeper.Edit(ctx, false, func(opened *vault.Editor) (string, error) {
		if err := opened.Remove(name); err != nil {
			return "", err
		}
		return c.keeper.Reply(clitext.HostVaultRemove, clitext.Params{clitext.ParamName: name}, opened.Home())
	}))
}

func (c commands) rotateRun(ctx context.Context, _ contracts.Input) (contracts.Result, error) {
	return cli.Data(c.keeper.Edit(ctx, false, func(opened *vault.Editor) (string, error) {
		if err := opened.Rotate(ctx); err != nil {
			return "", err
		}
		return c.keeper.Reply(clitext.HostVaultRotate, nil, opened.Home())
	}))
}

func (c commands) listRun(ctx context.Context, _ contracts.Input) (contracts.Result, error) {
	return cli.Data(c.keeper.read(ctx, func(opened *vault.Vault) (string, error) {
		return c.keeper.list(opened.Home(), opened.List())
	}))
}
