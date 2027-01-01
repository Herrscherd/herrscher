// Package vaultcmd declares the vault commands: it reads their arguments, changes or reads the vault, and renders what comes out of it.
package vaultcmd

import (
	"context"
	"errors"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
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

// Needs is what the vault commands work with. Console gives the value of a secret, and Language the language of one answer.
type Needs struct {
	Messages *clitext.Messages
	Language func() i18n.Language
	Console  Console
}

type commands struct{ Needs }

func (c commands) keeper() Keeper {
	return Keeper{Messages: c.Messages, Language: c.Language()}
}

// Family returns the vault commands over needs.
func Family(needs Needs) (command.FamilyNode, error) {
	verbs := commands{needs}
	var failures []error
	name := func(text string) command.Name { return cli.TreeName(text, &failures) }
	node := command.Family(
		name(FamilyName), contracts.RoleOwner,
		command.Leaf(name(verbSet), contracts.EffectAdmin, verbs.setRun).HumanDecides(cli.AlwaysHuman).Access(resource).
			Param(paramName, clitext.CmdParamVaultName, true).
			ValueParam(paramType, clitext.CmdParamVaultType, false),
		command.Leaf(name(verbRemove), contracts.EffectAdmin, verbs.removeRun).HumanDecides(cli.AlwaysHuman).Access(resource).
			Param(paramName, clitext.CmdParamVaultName, true),
		command.Leaf(name(verbRotate), contracts.EffectAdmin, verbs.rotateRun).HumanDecides(cli.AlwaysHuman).Access(resource),
		command.Leaf(name(verbList), contracts.EffectRead, verbs.listRun),
		exportLeaf(name(VerbExport), verbs.exportRun),
	).Sessions(command.SessionNever).Stewards(command.SessionNever)
	if len(failures) > 0 {
		return command.FamilyNode{}, errors.Join(failures...)
	}
	return node, nil
}

func (c commands) setRun(ctx context.Context, input command.Input) (contracts.Result, error) {
	name := strings.TrimSpace(input.Get(paramName))
	kind := strings.TrimSpace(input.Get(paramType))
	if kind == "" {
		kind = defaultType
	}
	keeper := c.keeper()
	value, err := c.Console.Read(keeper.Messages, keeper.Language)
	if err != nil {
		return contracts.Result{}, err
	}
	return cli.Data(keeper.edit(ctx, true, func(opened *vault.Editor) (string, error) {
		if err := opened.Set(name, kind, value); err != nil {
			return "", err
		}
		return keeper.Reply(clitext.HostVaultSet, clitext.Params{clitext.ParamName: name}, opened.Home())
	}))
}

func (c commands) removeRun(ctx context.Context, input command.Input) (contracts.Result, error) {
	name := strings.TrimSpace(input.Get(paramName))
	keeper := c.keeper()
	return cli.Data(keeper.edit(ctx, false, func(opened *vault.Editor) (string, error) {
		if err := opened.Remove(name); err != nil {
			return "", err
		}
		return keeper.Reply(clitext.HostVaultRemove, clitext.Params{clitext.ParamName: name}, opened.Home())
	}))
}

func (c commands) rotateRun(ctx context.Context, _ command.Input) (contracts.Result, error) {
	keeper := c.keeper()
	return cli.Data(keeper.edit(ctx, false, func(opened *vault.Editor) (string, error) {
		if err := opened.Rotate(ctx); err != nil {
			return "", err
		}
		return keeper.Reply(clitext.HostVaultRotate, nil, opened.Home())
	}))
}

func (c commands) listRun(ctx context.Context, _ command.Input) (contracts.Result, error) {
	keeper := c.keeper()
	var home vault.KeyHome
	var infos []vault.Info
	if err := keeper.read(ctx, func(opened *vault.Vault) error {
		home, infos = opened.Home(), opened.List()
		return nil
	}); err != nil {
		return contracts.Result{}, err
	}
	return cli.Rendered(newListing(home, infos), func(*clitext.Messages, i18n.Language) (string, error) {
		return keeper.list(home, infos)
	}), nil
}
