package host

import (
	"context"
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const orgResource = contracts.Resource(nsOrg)

type orgFamily struct {
	messages    *hostMessages
	cliMessages *clitext.Messages
	lang        languageSource
	store       *state.State
	relay       *relayHub
	usage       *usageSource
}

func mountOrgFamily(reg *cli.Registry, family orgFamily) error {
	node, err := family.node()
	if err != nil {
		return err
	}
	return mountNative(reg, node)
}

func (f orgFamily) node() (contracts.FamilyNode, error) {
	var failures []error
	name := func(text string) contracts.Name { return cli.TreeName(text, &failures) }
	node := contracts.Family(
		name(nsOrg), contracts.RoleMember,
		contracts.Leaf(name(verbCreate), contracts.EffectWrite, f.createRun).Access(orgResource),
		contracts.Leaf(name(verbOrgInvite), contracts.EffectWrite, f.inviteRun).Access(orgResource).
			ValueParam(orgRoleParam, clitext.CmdParamOrgRole, false),
		contracts.Leaf(name(verbOrgJoin), contracts.EffectWrite, f.joinRun).Role(contracts.RoleViewer).Self(true),
		contracts.Leaf(name(verbOrgMembers), contracts.EffectRead, f.membersRun).Role(contracts.RoleViewer),
		contracts.Leaf(name(verbOrgLeave), contracts.EffectWrite, f.leaveRun).Role(contracts.RoleViewer).Self(true),
		contracts.Leaf(name(verbOrgRemove), contracts.EffectWrite, f.removeRun).Access(orgResource),
		contracts.Leaf(name(verbOrgUsage), contracts.EffectRead, f.usageRun).Role(contracts.RoleViewer).
			Param(orgMemberParam, clitext.CmdParamOrgMember, false).
			Param(usageParamRange, clitext.CmdHelpUsageRange, false),
	).Sessions(contracts.SessionNever).Stewards(contracts.SessionNever)
	if len(failures) > 0 {
		return contracts.FamilyNode{}, errors.Join(failures...)
	}
	return node, nil
}

func (f orgFamily) createRun(ctx context.Context, in contracts.Input) (contracts.Result, error) {
	return cli.Data(createOrg(ctx, f.messages, f.cliMessages, f.lang(), f.store, in))
}

func (f orgFamily) inviteRun(ctx context.Context, in contracts.Input) (contracts.Result, error) {
	return cli.Data(inviteToOrg(ctx, f.messages, f.cliMessages, f.lang(), f.store, in))
}

func (f orgFamily) joinRun(ctx context.Context, in contracts.Input) (contracts.Result, error) {
	return cli.Data(joinOrg(ctx, f.messages, f.cliMessages, f.lang(), f.store, in))
}

func (f orgFamily) membersRun(ctx context.Context, in contracts.Input) (contracts.Result, error) {
	return cli.Data(listOrgMembers(ctx, f.messages, f.cliMessages, f.lang(), f.store, in))
}

func (f orgFamily) leaveRun(ctx context.Context, in contracts.Input) (contracts.Result, error) {
	return cli.Data(leaveOrg(ctx, f.messages, f.cliMessages, f.lang(), f.store, f.relay, in))
}

func (f orgFamily) removeRun(ctx context.Context, in contracts.Input) (contracts.Result, error) {
	return cli.Data(removeOrgMember(ctx, f.messages, f.cliMessages, f.lang(), f.store, f.relay, in))
}

func (f orgFamily) usageRun(ctx context.Context, in contracts.Input) (contracts.Result, error) {
	return cli.Data(orgUsage(ctx, f.messages, f.cliMessages, f.lang(), f.store, f.usage, in))
}
