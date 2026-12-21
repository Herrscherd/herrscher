package host

import (
	"context"
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const connectionResource = contracts.Resource(nsConnection)

type connectionFamily struct {
	messages    *hostMessages
	cliMessages *clitext.Messages
	lang        languageSource
	store       *state.State
	catalog     connectionCatalog
	relay       *relayHub
	sessions    *sessionTable
	secrets     secretSource
	tokens      connectionTokens
}

func mountConnectionFamily(reg *cli.Registry, family connectionFamily) error {
	node, err := family.node()
	if err != nil {
		return err
	}
	return mountNative(reg, node)
}

func (f connectionFamily) node() (contracts.FamilyNode, error) {
	var failures []error
	name := func(text string) contracts.Name { return cli.TreeName(text, &failures) }
	node := contracts.Family(
		name(nsConnection), contracts.RoleMember,
		contracts.Leaf(name("list"), contracts.EffectRead, f.listRun).Role(contracts.RoleOperator).Reach(contracts.UIReachAll()).
			Param(connSharedParam, clitext.CmdParamConnectionShared, false),
		contracts.Leaf(name("log"), contracts.EffectRead, f.logRun).Role(contracts.RoleOperator).
			ValueParam(connRefParam, clitext.CmdParamConnectionRef, false).
			ValueParam(connLimitParam, clitext.CmdParamConnectionLimit, false).
			Param(connGroupParam, clitext.CmdParamConnectionGroup, false),
		contracts.Leaf(name("add"), contracts.EffectWrite, f.addRun).Role(contracts.RoleOperator).Access(connectionResource).HumanDecides(alwaysHuman).
			ValueParam(connRefParam, clitext.CmdParamConnectionRef, false).
			ValueParam(connOwnerParam, clitext.CmdParamConnectionOwner, false).
			Param(connDefaultParam, clitext.CmdParamConnectionDefault, false).
			Param(connTokenParam, clitext.CmdParamConnectionOAuth, false).
			Param(connSubscriptionParam, clitext.CmdParamConnectionSubscription, false),
		contracts.Leaf(name("remove"), contracts.EffectWrite, f.removeRun).Role(contracts.RoleOperator).Access(connectionResource).HumanDecides(alwaysHuman).
			ValueParam(connRefParam, clitext.CmdParamConnectionRef, false),
		contracts.Leaf(name("revoke"), contracts.EffectWrite, f.revokeRun).Role(contracts.RoleOperator).Access(connectionResource).
			SessionParam(connSessionParam).
			ValueParam(connRefParam, clitext.CmdParamConnectionRef, false).
			ValueParam(connSessionParam, clitext.CmdParamConnectionSession, false),
		contracts.Leaf(name("default"), contracts.EffectWrite, f.defaultRun).Access(connectionResource).HumanDecides(alwaysHuman).
			ValueParam(connRefParam, clitext.CmdParamConnectionRef, false),
		contracts.Leaf(name("move"), contracts.EffectWrite, f.moveRun).Access(connectionResource).
			ValueParam(orgToParam, clitext.CmdParamConnectionTo, false),
		contracts.Leaf(name("share"), contracts.EffectWrite, f.shareRun).Access(connectionResource).
			ValueParam(connAccessParam, clitext.CmdParamConnectionAccess, false),
		contracts.Leaf(name("unshare"), contracts.EffectWrite, f.unshareRun).Access(connectionResource),
		contracts.Leaf(name("request"), contracts.EffectSend, f.requestRun).Sessions(contracts.SessionAll).Access(connectionResource).
			ValueParam(connRefParam, clitext.CmdParamConnectionRef, false).
			ValueParam(connAccessParam, clitext.CmdParamConnectionAccess, false),
	).Sessions(contracts.SessionNever).Stewards(contracts.SessionNever).RoleRefusal(string(errConnectionNeedsOperator.Key()))
	if len(failures) > 0 {
		return contracts.FamilyNode{}, errors.Join(failures...)
	}
	return node, nil
}

func (f connectionFamily) listRun(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	if input.Bool(connSharedParam) {
		return cli.Data(listShares(ctx, f.cliMessages, f.lang(), f.store, input))
	}
	return cli.Data(listConnections(ctx, f.messages, f.cliMessages, f.lang(), f.store, f.catalog, input.JSON))
}

func (f connectionFamily) logRun(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	return cli.Data(connectionLogText(ctx, f.messages, f.cliMessages, f.lang(), f.relay, f.store, input))
}

func (f connectionFamily) addRun(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	return cli.Data(addConnectionWithToken(ctx, f.messages, f.cliMessages, f.lang(), f.store, f.catalog, f.secrets, f.tokens, input))
}

func (f connectionFamily) removeRun(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	if err := removeConnectionWithToken(ctx, f.messages, f.store, f.catalog, f.tokens, input); err != nil {
		return contracts.Result{}, err
	}
	if connID, err := connectionIDOperand(input); err == nil {
		f.relay.revokeConnection(connID)
	}
	return contracts.Result{}, nil
}

func (f connectionFamily) revokeRun(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	return cli.Data(revokeRelayedGrants(ctx, f.cliMessages, f.lang(), f.relay, f.store, input))
}

func (f connectionFamily) defaultRun(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	return cli.Data(defaultConnection(ctx, f.messages, f.cliMessages, f.lang(), f.store, f.catalog, input))
}

func (f connectionFamily) moveRun(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	return cli.Data(moveConnection(ctx, f.messages, f.cliMessages, f.lang(), f.store, f.relay, input))
}

func (f connectionFamily) shareRun(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	return cli.Data(shareConnection(ctx, f.messages, f.cliMessages, f.lang(), f.store, f.catalog, f.relay, input))
}

func (f connectionFamily) unshareRun(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	return cli.Data(unshareConnection(ctx, f.cliMessages, f.lang(), f.store, f.relay, input))
}

func (f connectionFamily) requestRun(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	return cli.Data(requestConnection(ctx, f.messages, f.cliMessages, f.lang(), f.store, f.catalog, f.sessions, input))
}
