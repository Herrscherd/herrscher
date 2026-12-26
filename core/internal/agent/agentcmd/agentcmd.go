// Package agentcmd declares the commands of agents: it reads their arguments, asks the domain, and renders what it answers.
package agentcmd

import (
	"context"
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
)

// Family is the word every agent command starts with.
const Family = "agent"

const agentResource = contracts.Resource(Family)

const (
	verbCreate             = "create"
	verbDelete             = "delete"
	verbList               = "list"
	verbRename             = "rename"
	verbSetAccount         = "set-account"
	verbSetAvatar          = "set-avatar"
	verbSetBudget          = "set-budget"
	verbSetColor           = "set-color"
	verbSetDefault         = "set-default"
	verbSetDefaultReviewer = "set-default-reviewer"
	verbSetDescription     = "set-description"
	verbSetFallback        = "set-fallback"
	verbSetHost            = "set-host"
	verbSetLanguage        = "set-language"
	verbSetMemoryBudget    = "set-memory-budget"
	verbSetModel           = "set-model"
	verbSetReply           = "set-reply"
	verbSetSoul            = "set-soul"
	verbSetTags            = "set-tags"
	verbShow               = "show"
)

// Needs is everything the commands are built from. Language is the language of the operator.
type Needs struct {
	Messages *clitext.Messages
	Language func() i18n.Language
	Agents   *agent.Roster
}

type commands struct {
	Needs
}

type runner func(ctx context.Context, input contracts.Input) (contracts.Result, error)

// Mount adds the agent commands built from needs to reg.
func Mount(reg *cli.Registry, needs Needs) error {
	node, err := commands{Needs: needs}.family()
	if err != nil {
		return err
	}
	return reg.MountNative(node)
}

func (c commands) family() (contracts.FamilyNode, error) {
	var failures []error
	leaf := func(verb string, effect contracts.Effect, run runner) contracts.LeafNode {
		return contracts.Leaf(cli.TreeName(verb, &failures), effect, c.explained(run))
	}
	change := func(verb string, run runner) contracts.LeafNode {
		return leaf(verb, contracts.EffectWrite, run).Access(agentResource)
	}
	changeNamed := func(verb string, run runner) contracts.LeafNode {
		return change(verb, run).Param(paramName, clitext.CmdParamAgentName, true)
	}
	set := func(verb string, field agent.Field) contracts.LeafNode {
		return changeNamed(verb, c.setField(field)).Param(paramValue, clitext.CmdParamAgentValue, true)
	}
	node := contracts.Family(
		cli.TreeName(Family, &failures), contracts.RoleOperator,
		change(verbCreate, c.create).
			Param(paramName, clitext.CmdParamAgentCreateName, true).
			Param(paramSoul, clitext.CmdParamAgentCreateSoul, false).
			Param(paramMCP, clitext.CmdParamAgentCreateMcp, false).Secret().
			Param(paramBackend, clitext.CmdParamAgentCreateBackend, false).
			Param(paramCommand, clitext.CmdParamAgentCreateCmd, false).CommandLine().
			Param(paramHost, clitext.CmdParamAgentCreateHost, false).
			Param(paramTags, clitext.CmdParamAgentCreateTags, false),
		leaf(verbList, contracts.EffectRead, c.list).Core(true).Role(contracts.RoleViewer).Sessions(contracts.SessionAll),
		leaf(verbShow, contracts.EffectRead, c.show).Role(contracts.RoleViewer).Sessions(contracts.SessionAll).
			Param(paramName, clitext.CmdParamAgentShowName, true),
		change(verbSetSoul, c.setSoul).
			Param(paramName, clitext.CmdParamAgentShowName, true).
			Param(paramSoul, clitext.CmdParamAgentSetSoulSoul, true),
		change(verbSetReply, c.setReply).
			Param(paramName, clitext.CmdParamAgentSetReplyName, false).
			Param(paramRule, clitext.CmdParamAgentSetReplyRule, false),
		changeNamed(verbRename, c.rename).
			Param(paramNewName, clitext.CmdParamAgentNewName, true),
		changeNamed(verbDelete, c.remove),
		set(verbSetDescription, agent.FieldDescription),
		set(verbSetColor, agent.FieldColor),
		set(verbSetAvatar, agent.FieldAvatar),
		set(verbSetLanguage, agent.FieldLanguage),
		set(verbSetTags, agent.FieldTags),
		set(verbSetModel, agent.FieldModel),
		set(verbSetHost, agent.FieldHost),
		set(verbSetAccount, agent.FieldAccount),
		set(verbSetFallback, agent.FieldAccountFallback),
		changeNamed(verbSetBudget, c.setCaps).
			Param(string(agent.CapSessionCost), clitext.CmdParamAgentSessionCost, false),
		changeNamed(verbSetMemoryBudget, c.setCaps).
			Param(string(agent.CapMemoryRecall), clitext.CmdParamAgentMemoryRecall, false).
			Param(string(agent.CapSkillsMenu), clitext.CmdParamAgentSkillsMenu, false).
			Param(string(agent.CapSkillsExpansion), clitext.CmdParamAgentSkillsExpansion, false),
		change(verbSetDefault, c.setDefault).
			Param(paramName, clitext.CmdParamAgentName, false),
		change(verbSetDefaultReviewer, c.setDefaultReviewer).
			Param(paramName, clitext.CmdParamAgentName, false),
	)
	return node, errors.Join(failures...)
}

func (c commands) said(key clitext.Key, params clitext.Params) contracts.Result {
	return contracts.DataResult(c.text(key, params))
}

func (c commands) text(key clitext.Key, params clitext.Params) string {
	return c.Messages.For(c.Language()).Text(key, params)
}
