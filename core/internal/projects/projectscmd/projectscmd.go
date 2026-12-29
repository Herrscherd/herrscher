// Package projectscmd declares the commands of projects: it reads their arguments, asks the domain, and renders what it answers.
package projectscmd

import (
	"context"
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/projects"
)

// Family is the word every project command starts with.
const Family = "project"

const projectResource = contracts.Resource(Family)

const (
	verbAbbrevClear  = "abbrev-clear"
	verbAbbrevSet    = "abbrev-set"
	verbAdd          = "add"
	verbCreate       = "create"
	verbElement      = "element"
	verbHostAdd      = "host-add"
	verbInvite       = "invite"
	verbInviteRevoke = "invite-revoke"
	verbJoin         = "join"
	verbList         = "list"
	verbRemove       = "remove"
	verbRepoAdd      = "repo-add"
	verbRepoRemove   = "repo-remove"
	verbRole         = "role"
	verbShow         = "show"
	verbVisibility   = "visibility"
)

// Needs is everything the commands are built from. Language is the language of the operator.
type Needs struct {
	Messages *clitext.Messages
	Language func() i18n.Language
	Projects *projects.Projects
}

type commands struct {
	Needs
}

type runner func(ctx context.Context, input command.Input) (contracts.Result, error)

// Mount adds the project commands built from needs to reg.
func Mount(reg *cli.Registry, needs Needs) error {
	reg.SetHelpParams(clitext.CmdParamProjectRole, allowed(projects.Roles()))
	reg.SetHelpParams(clitext.CmdParamProjectVisibility, allowed(projects.Visibilities()))
	reg.SetHelpParams(clitext.CmdParamProjectKind, allowed(projects.ElementKinds()))
	node, err := commands{Needs: needs}.family()
	if err != nil {
		return err
	}
	return reg.MountNative(node)
}

func (c commands) family() (command.FamilyNode, error) {
	var failures []error
	leaf := func(verb string, effect contracts.Effect, run runner) command.LeafNode {
		return command.Leaf(cli.TreeName(verb, &failures), effect, c.explained(run))
	}
	change := func(verb string, run runner) command.LeafNode {
		return leaf(verb, contracts.EffectWrite, run).Access(projectResource).
			Param(paramProject, clitext.CmdParamProjectProject, true)
	}
	node := command.Family(
		cli.TreeName(Family, &failures), contracts.RoleMember,
		leaf(verbList, contracts.EffectRead, c.list).Role(contracts.RoleViewer).Sessions(command.SessionAll),
		leaf(verbShow, contracts.EffectRead, c.show).Role(contracts.RoleViewer).
			Param(paramName, clitext.CmdParamProjectName, true),
		leaf(verbCreate, contracts.EffectWrite, c.create).Role(contracts.RoleOperator).Access(projectResource).
			Param(paramName, clitext.CmdParamProjectName, true),
		change(verbAbbrevSet, c.setAbbrev).
			Param(paramAbbrev, clitext.CmdParamProjectAbbrev, true),
		change(verbAbbrevClear, c.clearAbbrev),
		change(verbRepoAdd, c.addRepo).Role(contracts.RoleOperator).
			Param(paramRepo, clitext.CmdParamProjectRepo, true),
		change(verbRepoRemove, c.removeRepo).Role(contracts.RoleOperator).
			Param(paramRepo, clitext.CmdParamProjectRepo, true),
		change(verbAdd, c.addMember).
			Param(paramMember, clitext.CmdParamProjectMember, true).
			Param(paramRole, clitext.CmdParamProjectRole, true),
		change(verbInvite, c.invite).
			Param(paramRole, clitext.CmdParamProjectRole, true),
		leaf(verbInviteRevoke, contracts.EffectWrite, c.revokeInvite).Access(projectResource),
		leaf(verbJoin, contracts.EffectWrite, c.join).Role(contracts.RoleViewer).Self(true),
		change(verbRemove, c.removeMember).
			Param(paramMember, clitext.CmdParamProjectMember, true),
		change(verbRole, c.setMemberRole).
			Param(paramMember, clitext.CmdParamProjectMember, true).
			Param(paramRole, clitext.CmdParamProjectRole, true),
		change(verbHostAdd, c.addHost).
			Param(paramHost, clitext.CmdParamProjectHost, true),
		change(verbVisibility, c.setVisibility).
			Param(paramVisibility, clitext.CmdParamProjectVisibility, true),
		change(verbElement, c.setElementVisibility).
			Param(paramKind, clitext.CmdParamProjectKind, true).
			Param(paramRef, clitext.CmdParamProjectRef, true).
			Param(paramVisibility, clitext.CmdParamProjectVisibility, true),
	).Sessions(command.SessionNever).Stewards(command.SessionNever).Daemon(command.DaemonIfRunning)
	return node, errors.Join(failures...)
}

func (c commands) explained(run runner) runner {
	return func(ctx context.Context, input command.Input) (contracts.Result, error) {
		result, err := run(ctx, input)
		if err != nil {
			return contracts.Result{}, projects.Explain(c.Messages, c.Language(), err)
		}
		return result, nil
	}
}

func (c commands) said(key clitext.Key, params clitext.Params) contracts.Result {
	return contracts.DataResult(c.text(key, params))
}

func (c commands) text(key clitext.Key, params clitext.Params) string {
	return c.Messages.For(c.Language()).Text(key, params)
}

func (c commands) roleLabel(role projects.Role) string {
	return c.text(role.LabelKey(), nil)
}
