// Package agentcmd declares the commands of agents: it reads their arguments, asks the domain, and renders what it answers.
package agentcmd

import (
	"context"
	"errors"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/authz"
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
	verbSetVisibility      = "set-visibility"
	verbShared             = "shared"
	verbTemplates          = "templates"
	verbSetShared          = "set-shared"
	verbShow               = "show"
	verbSoul               = "soul"
	verbHistory            = "history"
	verbWrite              = "write"
)

// SoulDrafter runs the one turn that writes a soul: it answers the prompt with the text the model wrote, and refuses the turn when the day cost cap is reached.
type SoulDrafter interface {
	Draft(ctx context.Context, prompt string) (string, error)
}

// Needs is everything the commands are built from. Language is the language of the operator. Memories counts what an agent remembers, and answers false when the count is not known or the caller may not have it. Plugin dispatches a command as the caller, which is how the picture of a connector is read. Soul writes drafts of souls. BotPending counts the approvals waiting in the sessions an agent runs on a gateway. BotDesk gives the bot desk of a running gateway kind, and BotCredential tells what the daemon holds of the bot token of an agent on a gateway. BotWait bounds the reading of a bot desk. BotMappings gives the role each platform group is mapped to, and BotApprovers lists the people who may answer requests.
type Needs struct {
	Messages       *clitext.Messages
	Language       func() i18n.Language
	Agents         *agent.Roster
	Memories       func(ctx context.Context, name string) (int, bool)
	BotPending     func(name, gateway string) int
	BotDesk        func(kind string) (gateway.BotDesk, bool)
	BotCredential  func(ctx context.Context, name, kind string) (BotCredential, bool)
	BotWait        time.Duration
	BotMappings    func() (map[string]authz.Role, error)
	BotApprovers   func() ([]authz.Approver, error)
	RunningSession agent.RunningSession
	Plugin         func(ctx context.Context, args []string) (contracts.Result, error)
	Soul           SoulDrafter
}

type commands struct {
	Needs
}

type runner func(ctx context.Context, input command.Input) (contracts.Result, error)

// Mount adds the agent commands built from needs to reg.
func Mount(reg *cli.Registry, needs Needs) error {
	agents := commands{Needs: needs}
	node, nodeErr := agents.family()
	soul, soulErr := agents.soulFamily()
	bot, botErr := agents.botFamily()
	if err := errors.Join(nodeErr, soulErr, botErr); err != nil {
		return err
	}
	return errors.Join(reg.MountNative(node), reg.MountNative(soul), reg.MountNative(bot))
}

func (c commands) family() (command.FamilyNode, error) {
	var failures []error
	leaf := func(verb string, effect contracts.Effect, run runner) command.LeafNode {
		return command.Leaf(cli.TreeName(verb, &failures), effect, c.explained(run))
	}
	change := func(verb string, run runner) command.LeafNode {
		return leaf(verb, contracts.EffectWrite, run).Access(agentResource)
	}
	changeNamed := func(verb string, run runner) command.LeafNode {
		return change(verb, run).Param(paramName, clitext.CmdParamAgentName, true).Operand()
	}
	set := func(verb string, field agent.Field) command.LeafNode {
		return changeNamed(verb, c.setField(field)).Param(paramValue, clitext.CmdParamAgentValue, true).Operand()
	}
	avatar, avatarErr := c.avatarGroup()
	node := command.Family(
		cli.TreeName(Family, &failures), contracts.RoleOperator,
		avatar,
		change(verbCreate, c.create).
			Param(paramName, clitext.CmdParamAgentCreateName, true).Operand().
			Param(paramSoul, clitext.CmdParamAgentCreateSoul, false).
			Param(paramMCP, clitext.CmdParamAgentCreateMcp, false).Secret().
			Param(paramBackend, clitext.CmdParamAgentCreateBackend, false).
			Param(paramCommand, clitext.CmdParamAgentCreateCmd, false).CommandLine().
			Param(paramHost, clitext.CmdParamAgentCreateHost, false).
			Param(paramTags, clitext.CmdParamAgentCreateTags, false),
		leaf(verbList, contracts.EffectRead, c.list).Core(true).Role(contracts.RoleViewer).Sessions(command.SessionAll),
		leaf(verbShow, contracts.EffectRead, c.show).Role(contracts.RoleViewer).Sessions(command.SessionAll).
			Param(paramName, clitext.CmdParamAgentShowName, true).Operand(),
		command.Group(
			cli.TreeName(verbSoul, &failures),
			leaf(verbHistory, contracts.EffectRead, c.soulHistory).Role(contracts.RoleViewer).Sessions(command.SessionAll).
				Param(paramName, clitext.CmdParamAgentShowName, true).Operand(),
			command.Leaf(cli.TreeName(verbWrite, &failures), contracts.EffectWrite, c.explained(c.writeSoul)).Access(agentResource).Sessions(command.SessionNever).Stewards(command.SessionNever).Bound(agent.SoulDraftTimeout).
				Param(paramPrompt, clitext.CmdParamSoulWritePrompt, true).
				Param(paramSoul, clitext.CmdParamSoulWriteSoul, false),
		),
		change(verbSetSoul, c.setSoul).
			Param(paramName, clitext.CmdParamAgentShowName, true).Operand().
			Param(paramSoul, clitext.CmdParamAgentSetSoulSoul, true),
		change(verbSetReply, c.setReply).
			Param(paramName, clitext.CmdParamAgentSetReplyName, false).
			Param(paramRule, clitext.CmdParamAgentSetReplyRule, false),
		changeNamed(verbRename, c.rename).
			Param(paramNewName, clitext.CmdParamAgentNewName, true).Operand(),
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
		set(verbSetVisibility, agent.FieldVisibility),
		changeNamed(verbSetBudget, c.setCaps).
			Param(string(agent.CapSessionCost), clitext.CmdParamAgentSessionCost, false),
		changeNamed(verbSetMemoryBudget, c.setCaps).
			Param(string(agent.CapMemoryRecall), clitext.CmdParamAgentMemoryRecall, false).
			Param(string(agent.CapSkillsMenu), clitext.CmdParamAgentSkillsMenu, false).
			Param(string(agent.CapSkillsExpansion), clitext.CmdParamAgentSkillsExpansion, false),
		change(verbSetDefault, c.setDefault).
			Param(paramName, clitext.CmdParamAgentName, false).Operand(),
		change(verbSetDefaultReviewer, c.setDefaultReviewer).
			Param(paramName, clitext.CmdParamAgentName, false).Operand(),
	)
	return node, errors.Join(errors.Join(failures...), avatarErr)
}

func (c commands) soulFamily() (command.FamilyNode, error) {
	var failures []error
	node := command.Family(
		cli.TreeName(verbSoul, &failures), contracts.RoleOperator,
		command.Leaf(cli.TreeName(verbShared, &failures), contracts.EffectRead, c.explained(c.sharedSoul)).Role(contracts.RoleViewer).Sessions(command.SessionAll),
		command.Leaf(cli.TreeName(verbTemplates, &failures), contracts.EffectRead, c.explained(c.soulTemplates)).Role(contracts.RoleViewer).Sessions(command.SessionAll),
		command.Leaf(cli.TreeName(verbSetShared, &failures), contracts.EffectWrite, c.explained(c.setShared)).Access(agentResource).
			Param(paramName, clitext.CmdParamSoulSetSharedName, true).
			Param(paramSoul, clitext.CmdParamSoulSetSharedSoul, true),
	)
	return node, errors.Join(failures...)
}

func (c commands) said(key clitext.Key, params clitext.Params) contracts.Result {
	return contracts.DataResult(c.text(key, params))
}

func (c commands) text(key clitext.Key, params clitext.Params) string {
	return c.Messages.For(c.Language()).Text(key, params)
}
