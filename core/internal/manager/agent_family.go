package manager

import (
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
)

const (
	agentFamily   = "agent"
	agentResource = contracts.Resource(agentFamily)
)

// AgentFamily returns the agent family of the command tree, whose leaves run on the Handler.
func (h *Handler) AgentFamily() (contracts.FamilyNode, error) {
	var failures []error
	name := func(text string) contracts.Name { return cli.TreeName(text, &failures) }
	node := contracts.Family(
		name(agentFamily), contracts.RoleOperator,
		contracts.Leaf(name("create"), contracts.EffectWrite, h.agentCreateRun).Access(agentResource).
			Param("name", clitext.CmdParamAgentCreateName, true).
			Param("soul", clitext.CmdParamAgentCreateSoul, false).
			Param("mcp", clitext.CmdParamAgentCreateMcp, false).Secret().
			Param("backend", clitext.CmdParamAgentCreateBackend, false).
			Param("cmd", clitext.CmdParamAgentCreateCmd, false).CommandLine().
			Param("host", clitext.CmdParamAgentCreateHost, false).
			Param("tags", clitext.CmdParamAgentCreateTags, false),
		contracts.Leaf(name("list"), contracts.EffectRead, h.agentListRun).Core(true).Role(contracts.RoleViewer).Sessions(contracts.SessionAll),
		contracts.Leaf(name("show"), contracts.EffectRead, h.agentShowRun).Role(contracts.RoleViewer).Sessions(contracts.SessionAll).
			Param("name", clitext.CmdParamAgentShowName, true),
		contracts.Leaf(name("set-soul"), contracts.EffectWrite, h.agentSetSoulRun).Access(agentResource).
			Param("name", clitext.CmdParamAgentShowName, true).
			Param("soul", clitext.CmdParamAgentSetSoulSoul, true),
		contracts.Leaf(name("set-reply"), contracts.EffectWrite, h.agentSetReplyRun).Access(agentResource).
			Param("name", clitext.CmdParamAgentSetReplyName, false).
			Param("rule", clitext.CmdParamAgentSetReplyRule, false),
		contracts.Leaf(name("rename"), contracts.EffectWrite, h.agentRenameRun).Access(agentResource).
			Param("name", clitext.CmdParamAgentName, true).
			Param("new-name", clitext.CmdParamAgentNewName, true),
		contracts.Leaf(name("delete"), contracts.EffectWrite, h.agentDeleteRun).Access(agentResource).
			Param("name", clitext.CmdParamAgentName, true),
		contracts.Leaf(name("set-description"), contracts.EffectWrite, h.agentSetFieldRun("description", h.agents.SetDescription)).Access(agentResource).
			Param("name", clitext.CmdParamAgentName, true).
			Param("value", clitext.CmdParamAgentValue, true),
		contracts.Leaf(name("set-color"), contracts.EffectWrite, h.agentSetFieldRun("color", h.agents.SetColor)).Access(agentResource).
			Param("name", clitext.CmdParamAgentName, true).
			Param("value", clitext.CmdParamAgentValue, true),
		contracts.Leaf(name("set-avatar"), contracts.EffectWrite, h.agentSetFieldRun("avatar", h.agents.SetAvatar)).Access(agentResource).
			Param("name", clitext.CmdParamAgentName, true).
			Param("value", clitext.CmdParamAgentValue, true),
		contracts.Leaf(name("set-language"), contracts.EffectWrite, h.agentSetFieldRun("language", h.agents.SetLanguage)).Access(agentResource).
			Param("name", clitext.CmdParamAgentName, true).
			Param("value", clitext.CmdParamAgentValue, true),
		contracts.Leaf(name("set-tags"), contracts.EffectWrite, h.agentSetFieldRun("tags", h.setTags)).Access(agentResource).
			Param("name", clitext.CmdParamAgentName, true).
			Param("value", clitext.CmdParamAgentValue, true),
		contracts.Leaf(name("set-model"), contracts.EffectWrite, h.agentSetFieldRun("model", h.agents.SetModel)).Access(agentResource).
			Param("name", clitext.CmdParamAgentName, true).
			Param("value", clitext.CmdParamAgentValue, true),
		contracts.Leaf(name("set-host"), contracts.EffectWrite, h.agentSetFieldRun("host", h.setHost)).Access(agentResource).
			Param("name", clitext.CmdParamAgentName, true).
			Param("value", clitext.CmdParamAgentValue, true),
		contracts.Leaf(name("set-account"), contracts.EffectWrite, h.agentSetFieldRun("account", h.agents.SetAccount)).Access(agentResource).
			Param("name", clitext.CmdParamAgentName, true).
			Param("value", clitext.CmdParamAgentValue, true),
		contracts.Leaf(name("set-fallback"), contracts.EffectWrite, h.agentSetFieldRun("account-fallback", h.setFallback)).Access(agentResource).
			Param("name", clitext.CmdParamAgentName, true).
			Param("value", clitext.CmdParamAgentValue, true),
		contracts.Leaf(name("set-budget"), contracts.EffectWrite, h.agentSetBudgetRun).Access(agentResource).
			Param("name", clitext.CmdParamAgentName, true).
			Param("session-cost", clitext.CmdParamAgentSessionCost, false),
		contracts.Leaf(name("set-memory-budget"), contracts.EffectWrite, h.agentSetBudgetRun).Access(agentResource).
			Param("name", clitext.CmdParamAgentName, true).
			Param("memory-recall", clitext.CmdParamAgentMemoryRecall, false).
			Param("skills-menu", clitext.CmdParamAgentSkillsMenu, false).
			Param("skills-expansion", clitext.CmdParamAgentSkillsExpansion, false),
		contracts.Leaf(name("set-default"), contracts.EffectWrite, h.agentSetDefaultRun).Access(agentResource).
			Param("name", clitext.CmdParamAgentName, false),
	)
	if len(failures) > 0 {
		return contracts.FamilyNode{}, errors.Join(failures...)
	}
	return node, nil
}
