// Package connectioncmd declares the connection commands: it reads their arguments, asks the domain, and renders what it answers.
package connectioncmd

import (
	"context"
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/connection"
)

// FamilyName is the word every connection command starts with.
const FamilyName = "connection"

const (
	verbAdd     = "add"
	verbDefault = "default"
	verbList    = "list"
	verbLog     = "log"
	verbMove    = "move"
	verbRemove  = "remove"
	verbRequest = "request"
	verbRevoke  = "revoke"
	verbShare   = "share"
	verbUnshare = "unshare"
)

const (
	paramAccess       = "access"
	paramDefault      = "default"
	paramGroup        = "group"
	paramLimit        = "limit"
	paramOwner        = "owner"
	paramRef          = "ref"
	paramSession      = "session"
	paramShared       = "shared"
	paramSubscription = "subscription"
	paramTo           = "to"
	paramToken        = "token"
)

const resource = contracts.Resource(FamilyName)

// Needs is everything the connection commands are built from. Language is the language of the operator, and Secret asks them for a secret. Move gives a connection to an organisation, and Request asks a manager of the connection for an access: both answer in the words of the operator.
type Needs struct {
	Registry *connection.Registry
	Sharing  *connection.Sharing
	Log      *connection.Log
	Messages *clitext.Messages
	Language func() i18n.Language
	Secret   func() (string, error)
	Move     func(ctx context.Context, connID, target string) (string, error)
	Request  func(ctx context.Context, connID, access string) (string, error)
}

type commands struct {
	Needs
}

type runner func(ctx context.Context, input contracts.Input) (contracts.Result, error)

// Family returns the connection commands built from needs.
func Family(needs Needs) (contracts.FamilyNode, error) {
	verbs := commands{Needs: needs}
	var failures []error
	leaf := func(verb string, effect contracts.Effect, run runner) contracts.LeafNode {
		return contracts.Leaf(cli.TreeName(verb, &failures), effect, verbs.refusing(run))
	}
	node := contracts.Family(
		cli.TreeName(FamilyName, &failures), contracts.RoleMember,
		leaf(verbList, contracts.EffectRead, verbs.list).Role(contracts.RoleOperator).Reach(contracts.UIReachAll()).
			Param(paramShared, clitext.CmdParamConnectionShared, false),
		leaf(verbLog, contracts.EffectRead, verbs.log).Role(contracts.RoleOperator).
			ValueParam(paramRef, clitext.CmdParamConnectionRef, false).
			ValueParam(paramLimit, clitext.CmdParamConnectionLimit, false).
			Param(paramGroup, clitext.CmdParamConnectionGroup, false),
		leaf(verbAdd, contracts.EffectWrite, verbs.add).Role(contracts.RoleOperator).Access(resource).HumanDecides(cli.AlwaysHuman).
			ValueParam(paramRef, clitext.CmdParamConnectionRef, false).
			ValueParam(paramOwner, clitext.CmdParamConnectionOwner, false).
			Param(paramDefault, clitext.CmdParamConnectionDefault, false).
			Param(paramToken, clitext.CmdParamConnectionOAuth, false).
			Param(paramSubscription, clitext.CmdParamConnectionSubscription, false),
		leaf(verbRemove, contracts.EffectWrite, verbs.remove).Role(contracts.RoleOperator).Access(resource).HumanDecides(cli.AlwaysHuman).
			ValueParam(paramRef, clitext.CmdParamConnectionRef, false),
		leaf(verbRevoke, contracts.EffectWrite, verbs.revoke).Role(contracts.RoleOperator).Access(resource).
			SessionParam(paramSession).
			ValueParam(paramRef, clitext.CmdParamConnectionRef, false).
			ValueParam(paramSession, clitext.CmdParamConnectionSession, false),
		leaf(verbDefault, contracts.EffectWrite, verbs.makeDefault).Access(resource).HumanDecides(cli.AlwaysHuman).
			ValueParam(paramRef, clitext.CmdParamConnectionRef, false),
		leaf(verbMove, contracts.EffectWrite, verbs.move).Access(resource).
			ValueParam(paramTo, clitext.CmdParamConnectionTo, false),
		leaf(verbShare, contracts.EffectWrite, verbs.share).Access(resource).
			ValueParam(paramAccess, clitext.CmdParamConnectionAccess, false),
		leaf(verbUnshare, contracts.EffectWrite, verbs.unshare).Access(resource),
		leaf(verbRequest, contracts.EffectSend, verbs.request).Sessions(contracts.SessionAll).Access(resource).
			ValueParam(paramRef, clitext.CmdParamConnectionRef, false).
			ValueParam(paramAccess, clitext.CmdParamConnectionAccess, false),
	).Sessions(contracts.SessionNever).Stewards(contracts.SessionNever).RoleRefusal(string(ErrNeedsOperator.Key()))
	if len(failures) > 0 {
		return contracts.FamilyNode{}, errors.Join(failures...)
	}
	return node, nil
}

func (c commands) text(key clitext.Key, params clitext.Params) string {
	return c.Messages.For(c.Language()).Text(key, params)
}
