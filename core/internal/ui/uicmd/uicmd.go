// Package uicmd declares the ui commands: they read the arguments, ask the ui domain, and answer the JSON the app reads.
package uicmd

import (
	"context"
	"encoding/json"
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/ui"
)

const (
	family            = "ui"
	groupProfile      = "prefs"
	groupApps         = "apps"
	verbContributions = "contributions"
	verbCatalog       = "catalog"
	verbGet           = "get"
	verbSet           = "set"
	verbReset         = "reset"
	verbList          = "list"
	verbDelete        = "delete"
	paramProfile      = "profile"
	paramRevision     = "revision"
	paramIfRevision   = "if-revision"
	paramAppID        = "id"
	paramApp          = "app"
	resource          = contracts.Resource(family)
)

// Needs is what the commands run on. Language is the language of the operator, for a caller that names none.
type Needs struct {
	Language   func() i18n.Language
	Interfaces *ui.Interfaces
	Apps       *ui.Apps
	Profiles   *ui.Profiles
}

type commands struct{ Needs }

// Mount adds the ui family to reg.
func Mount(reg *cli.Registry, needs Needs) error {
	run := commands{Needs: needs}
	var failures []error
	name := func(text string) command.Name { return cli.TreeName(text, &failures) }
	node := command.Family(
		name(family), contracts.RoleViewer,
		command.Leaf(name(verbContributions), contracts.EffectRead, run.contributions).
			Sessions(command.SessionReads).Stewards(command.SessionAll),
		command.Leaf(name(verbCatalog), contracts.EffectRead, run.catalog).
			Sessions(command.SessionReads).Stewards(command.SessionAll),
		command.Group(
			name(groupProfile),
			command.Leaf(name(verbGet), contracts.EffectRead, run.profile).Param(paramRevision, clitext.CmdParamUIRevision, false),
			command.Leaf(name(verbSet), contracts.EffectWrite, run.setProfile).Role(contracts.RoleMember).Access(resource).ValueParam(paramProfile, clitext.CmdParamUIProfile, true).ValueParam(paramIfRevision, clitext.CmdParamUIIfRevision, false),
			command.Leaf(name(verbReset), contracts.EffectWrite, run.resetProfile).Role(contracts.RoleMember).Access(resource).ValueParam(paramIfRevision, clitext.CmdParamUIResetIfRevision, false),
		),
		command.Group(
			name(groupApps),
			command.Leaf(name(verbList), contracts.EffectRead, run.apps),
			command.Leaf(name(verbGet), contracts.EffectRead, run.app).ValueParam(paramAppID, clitext.CmdParamUIAppID, true),
			command.Leaf(name(verbSet), contracts.EffectWrite, run.setApp).Role(contracts.RoleMember).Access(resource).ValueParam(paramAppID, clitext.CmdParamUIAppID, true).ValueParam(paramApp, clitext.CmdParamUIAppDoc, true).ValueParam(paramIfRevision, clitext.CmdParamUIIfRevision, false),
			command.Leaf(name(verbDelete), contracts.EffectWrite, run.deleteApp).Role(contracts.RoleMember).Access(resource).ValueParam(paramAppID, clitext.CmdParamUIAppID, true).ValueParam(paramIfRevision, clitext.CmdParamUIIfRevision, false),
		),
	).Sessions(command.SessionNever).Stewards(command.SessionNever)
	if len(failures) > 0 {
		return errors.Join(failures...)
	}
	return reg.MountNative(node)
}

func (c commands) contributions(ctx context.Context, _ command.Input) (contracts.Result, error) {
	return answer(c.Interfaces.Contributions(ctx))
}

func (c commands) catalog(ctx context.Context, _ command.Input) (contracts.Result, error) {
	return answer(c.Interfaces.Catalog(ctx, clitext.CallerLanguage(ctx, c.Language)))
}

func expected(input command.Input) ui.Expected {
	revision, given := input.Lookup(paramIfRevision)
	return ui.Expected{Revision: revision, Given: given}
}

func answer[T any](value T) (contracts.Result, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(string(raw)), nil
}
