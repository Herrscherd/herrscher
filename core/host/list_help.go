package host

import (
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/manager"
	"github.com/Herrscherd/herrscher/core/language"
)

func addListHelp(reg *cli.Registry) {
	setChoices(reg, clitext.ParamChoices, language.Settings(), clitext.CmdHelpSessionLang, clitext.CmdParamSessionLangLang, clitext.CmdParamSetLangLang)
	setChoices(reg, clitext.ParamChoices, agent.ReplyRuleNames(), clitext.CmdHelpAgentSetReply, clitext.CmdParamAgentSetReplyRule)
	setChoices(reg, clitext.ParamChoices, connectors.AccessNames(), clitext.CmdHelpConnectorGrant, clitext.CmdParamConnectorAccess, clitext.CmdParamConnectorAgents)
	setChoices(reg, clitext.ParamChoices, whatValues(), clitext.CmdParamSessionRewindWhat)
	setChoices(reg, clitext.ParamChoices, connectionLevelNames(), clitext.CmdParamConnectionAccess)
	setChoices(reg, clitext.ParamChoices, issueStateNames(), clitext.CmdParamSessionIssueState)
	setChoices(reg, clitext.ParamChoices, mcpToolRuleNames(), clitext.CmdParamMCPRule)
	setChoices(reg, clitext.ParamChoices, mcpTransports(), clitext.CmdParamMCPTransport)
	setChoices(reg, clitext.ParamChoices, manager.HandoffModeNames(), clitext.CmdParamSessionSwitchHandoff)
	setChoices(reg, clitext.ParamChoices, setupToneNames(), clitext.CmdHelpSetupCheck)
	setChoices(reg, clitext.ParamModes, approvalModeNames(), clitext.CmdHelpApproveMode, clitext.CmdHelpSessionSetMode, clitext.CmdParamSessionCreateApprovals)
	setSyntax(reg, clitext.ParamModes, approval.ModeNames(" | "), clitext.CmdParamApproveModeMode, clitext.CmdParamSessionSetModeMode)
}

func setChoices(reg *cli.Registry, param string, items []string, keys ...clitext.Key) {
	for _, key := range keys {
		reg.SetHelpParams(key, clitext.Params{param: clitext.Choices(items)})
	}
}

func setSyntax(reg *cli.Registry, param, syntax string, keys ...clitext.Key) {
	for _, key := range keys {
		reg.SetHelpParams(key, clitext.Params{param: syntax})
	}
}

func approvalModeNames() []string {
	modes := approval.Modes()
	names := make([]string, 0, len(modes))
	for _, mode := range modes {
		names = append(names, mode.String())
	}
	return names
}
