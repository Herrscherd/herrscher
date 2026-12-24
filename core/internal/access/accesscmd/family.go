// Package accesscmd declares the role commands: it reads their arguments, asks the domain, and renders what it answers.
package accesscmd

import (
	"context"
	"errors"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/access"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/localized"
)

// FamilyName is the word every role command starts with.
const FamilyName = "role"

const (
	verbAdd    = "add"
	verbGrant  = "grant"
	verbList   = "list"
	verbMap    = "map"
	verbRemove = "remove"
	verbRevoke = "revoke"
	verbShow   = "show"
)

const (
	paramGroup     = "group"
	paramLabel     = "label"
	paramPrincipal = "principal"
	paramRole      = "role"
)

const (
	helpRoles = "Roles"
	resource  = contracts.Resource(FamilyName)
)

// ErrNeedsLocal refuses the role commands to everyone but the local operator until a role is granted.
var ErrNeedsLocal = localized.NewSentinel(clitext.FaultRoleNeedsLocal, "the role verbs need a role table: until one exists only the local operator runs them, so grant the first role from the local shell with `role grant`")

// ErrPrincipalMissing reports a command that names no principal.
var ErrPrincipalMissing = localized.NewSentinel(clitext.HostFaultPrincipalMissing, "name a principal (see `role list`)")

var errGrantPrincipalMissing = localized.NewSentinel(clitext.HostFaultPrincipalExample, "name a principal: a refusal spells it, e.g. chat:1234")

// Needs is everything the role commands are built from. Language is the language of the operator, and Verbs lists the commands of herrscher at the time of the call, under the rules in force.
type Needs struct {
	Roles    *access.Roles
	Mappings *access.Mappings
	Messages *clitext.Messages
	Language func() i18n.Language
	Verbs    func() []authz.Verb
}

type commands struct {
	Needs
}

type runner func(ctx context.Context, input contracts.Input) (contracts.Result, error)

// Mount adds the role commands built from needs to reg.
func Mount(reg *cli.Registry, needs Needs) error {
	reg.SetHelpParams(clitext.CmdParamRoleGrantRole, clitext.Params{helpRoles: clitext.Choices(access.Names(authz.GrantableRoles()))})
	reg.SetHelpParams(clitext.CmdParamRoleMapRole, clitext.Params{helpRoles: clitext.Choices(access.Names(authz.MappableRoles()))})
	node, err := family(needs)
	if err != nil {
		return err
	}
	return reg.MountNative(node)
}

func family(needs Needs) (contracts.FamilyNode, error) {
	verbs := commands{Needs: needs}
	var failures []error
	leaf := func(verb string, effect contracts.Effect, run runner) contracts.LeafNode {
		return contracts.Leaf(cli.TreeName(verb, &failures), effect, verbs.refusing(run))
	}
	node := contracts.Family(
		cli.TreeName(FamilyName, &failures), contracts.RoleOwner,
		leaf(verbList, contracts.EffectRead, verbs.list),
		leaf(verbGrant, contracts.EffectAdmin, verbs.grant).HumanDecides(cli.AlwaysHuman).Access(resource).
			ValueParam(paramPrincipal, clitext.CmdParamRoleGrantPrincipal, false).
			ValueParam(paramRole, clitext.CmdParamRoleGrantRole, false).
			ValueParam(paramLabel, clitext.CmdParamRoleGrantLabel, false),
		leaf(verbRevoke, contracts.EffectAdmin, verbs.revoke).HumanDecides(cli.AlwaysHuman).Access(resource).
			ValueParam(paramPrincipal, clitext.CmdParamRoleShowPrincipal, false),
		leaf(verbShow, contracts.EffectRead, verbs.show).
			ValueParam(paramPrincipal, clitext.CmdParamRoleShowPrincipal, false),
		contracts.Group(
			cli.TreeName(verbMap, &failures),
			leaf(verbAdd, contracts.EffectAdmin, verbs.addMapping).Access(resource).
				ValueParam(paramGroup, clitext.CmdParamRoleMapGroup, false).
				ValueParam(paramRole, clitext.CmdParamRoleMapRole, false),
			leaf(verbRemove, contracts.EffectAdmin, verbs.removeMapping).Access(resource).
				ValueParam(paramGroup, clitext.CmdParamRoleMapGroup, false),
			leaf(verbList, contracts.EffectRead, verbs.listMappings),
		).Role(contracts.RoleOperator),
	).Sessions(contracts.SessionNever).Stewards(contracts.SessionNever).Daemon(contracts.DaemonIfRunning).RoleRefusal(string(ErrNeedsLocal.Key()))
	if len(failures) > 0 {
		return contracts.FamilyNode{}, errors.Join(failures...)
	}
	return node, nil
}

func (c commands) text(key clitext.Key, params clitext.Params) string {
	return c.Messages.For(c.Language()).Text(key, params)
}

func (c commands) refusing(run runner) runner {
	return func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		result, err := run(ctx, input)
		if err != nil {
			return contracts.Result{}, explain(c.Messages, c.Language(), err)
		}
		return result, nil
	}
}

type roleOperands struct {
	holder string
	role   string
}

func operandsOf(input contracts.Input, holderParam string) roleOperands {
	rest := input.Rest
	holder := strings.TrimSpace(input.Get(holderParam))
	if holder == "" && len(rest) > 0 {
		holder, rest = strings.TrimSpace(rest[0]), rest[1:]
	}
	role := strings.TrimSpace(input.Get(paramRole))
	if role == "" && len(rest) > 0 {
		role = strings.TrimSpace(rest[len(rest)-1])
	}
	return roleOperands{holder: holder, role: role}
}
