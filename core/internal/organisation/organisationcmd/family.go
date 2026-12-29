// Package organisationcmd declares the commands of people and of organisations: it reads their arguments, asks the domain, and renders what it answers.
package organisationcmd

import (
	"context"
	"errors"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
	"github.com/Herrscherd/herrscher/core/localized"
)

const (
	// OrgFamily is the word every organisation command starts with.
	OrgFamily = "org"
	// PersonFamily is the word every person command starts with.
	PersonFamily = "person"
)

const (
	verbAdd     = "add"
	verbCreate  = "create"
	verbInvite  = "invite"
	verbJoin    = "join"
	verbLeave   = "leave"
	verbLink    = "link"
	verbList    = "list"
	verbMembers = "members"
	verbRemove  = "remove"
	verbUsage   = "usage"
)

const (
	paramID     = "id"
	paramMember = "member"
	paramRange  = "range"
	paramRole   = "role"
)

const (
	orgResource    = contracts.Resource(OrgFamily)
	personResource = contracts.Resource(PersonFamily)
)

// ErrPersonNeedsOperator refuses the person commands to everyone but the owner and the operator.
var ErrPersonNeedsOperator = localized.NewSentinel(clitext.HostFaultPersonOperator, "herrscher: the person verbs are run by the owner or the operator only; until a role is granted, only the local owner runs them")

// People keeps the registered people and the identities they hold.
type People interface {
	AddPerson(person organisation.Person) error
	LinkIdentities(person string, identities []string) (organisation.Person, error)
	SnapshotPeople() []organisation.Person
}

// Needs is everything the commands are built from. Language is the language of the operator.
type Needs struct {
	Messages      *clitext.Messages
	Language      func() i18n.Language
	People        People
	Organisations *organisation.Organisations
}

type commands struct {
	Needs
}

type runner func(ctx context.Context, input command.Input) (contracts.Result, error)

// Mount adds the person and the organisation commands built from needs to reg.
func Mount(reg *cli.Registry, needs Needs) error {
	reg.SetHelpParams(clitext.CmdParamOrgRole, clitext.Params{clitext.ParamChoices: clitext.Choices(organisation.RoleNames())})
	verbs := commands{Needs: needs}
	for _, family := range []func() (command.FamilyNode, error){verbs.personFamily, verbs.orgFamily} {
		node, err := family()
		if err != nil {
			return err
		}
		if err := reg.MountNative(node); err != nil {
			return err
		}
	}
	return nil
}

func (c commands) orgFamily() (command.FamilyNode, error) {
	var failures []error
	leaf := func(verb string, effect contracts.Effect, run runner) command.LeafNode {
		return command.Leaf(cli.TreeName(verb, &failures), effect, c.explained(run))
	}
	node := command.Family(
		cli.TreeName(OrgFamily, &failures), contracts.RoleMember,
		leaf(verbCreate, contracts.EffectWrite, c.create).Access(orgResource),
		leaf(verbInvite, contracts.EffectWrite, c.invite).Access(orgResource).
			ValueParam(paramRole, clitext.CmdParamOrgRole, false),
		leaf(verbJoin, contracts.EffectWrite, c.join).Role(contracts.RoleViewer).Self(true),
		leaf(verbMembers, contracts.EffectRead, c.members).Role(contracts.RoleViewer),
		leaf(verbLeave, contracts.EffectWrite, c.leave).Role(contracts.RoleViewer).Self(true),
		leaf(verbRemove, contracts.EffectWrite, c.remove).Access(orgResource),
		leaf(verbUsage, contracts.EffectRead, c.usage).Role(contracts.RoleViewer).
			Param(paramMember, clitext.CmdParamOrgMember, false).
			Param(paramRange, clitext.CmdParamUsageRange, false),
	).Sessions(command.SessionNever).Stewards(command.SessionNever)
	return node, errors.Join(failures...)
}

func (c commands) personFamily() (command.FamilyNode, error) {
	var failures []error
	leaf := func(verb string, effect contracts.Effect, run runner) command.LeafNode {
		return command.Leaf(cli.TreeName(verb, &failures), effect, c.explained(run))
	}
	node := command.Family(
		cli.TreeName(PersonFamily, &failures), contracts.RoleOperator,
		leaf(verbAdd, contracts.EffectAdmin, c.addPerson).HumanDecides(cli.AlwaysHuman).Access(personResource).
			ValueParam(paramID, clitext.CmdParamPersonID, false),
		leaf(verbLink, contracts.EffectAdmin, c.linkPerson).HumanDecides(cli.AlwaysHuman).Access(personResource).
			ValueParam(paramID, clitext.CmdParamPersonID, false),
		leaf(verbList, contracts.EffectRead, c.listPeople),
	).Sessions(command.SessionNever).Stewards(command.SessionNever).RoleRefusal(string(ErrPersonNeedsOperator.Key()))
	return node, errors.Join(failures...)
}

func (c commands) explained(run runner) runner {
	return func(ctx context.Context, input command.Input) (contracts.Result, error) {
		result, err := run(ctx, input)
		if err != nil {
			return contracts.Result{}, organisation.Explain(c.Messages, err)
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

func operand(input command.Input, position int) string {
	if len(input.Rest) <= position {
		return ""
	}
	return strings.TrimSpace(input.Rest[position])
}
