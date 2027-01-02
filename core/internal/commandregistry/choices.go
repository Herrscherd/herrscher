package commandregistry

import (
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/connectors/connectorcmd"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/agent/bots"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/checkpoint/checkpointcmd"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/mcp"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpcmd"
	"github.com/Herrscherd/herrscher/core/internal/session/sessioncmd"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge"
	"github.com/Herrscherd/herrscher/core/language"
	"github.com/Herrscherd/herrscher/core/terminalcmd"
)

const (
	familyAgent   = "agent"
	familyApprove = "approve"
	familyBot     = "bot"
	familySession = "session"
)

func addChoices(reg *cli.Registry) {
	setChoices(reg, clitext.ParamChoices, language.Settings(), clitext.CommandHelpKey([]string{familySession, "lang"}), clitext.CmdParamSessionLangLang, clitext.CmdParamSetLangLang)
	setChoices(reg, clitext.ParamChoices, agent.ReplyRuleNames(), clitext.CommandHelpKey([]string{familyAgent, "set-reply"}), clitext.CmdParamAgentSetReplyRule)
	setChoices(reg, clitext.ParamChoices, bots.SwitchNames(), clitext.CommandHelpKey([]string{familyBot, "set"}), clitext.CmdParamBotActive, clitext.CmdParamBotInheritImage, clitext.CmdParamBotInheritName, clitext.CmdParamBotShowSession)
	setChoices(reg, clitext.ParamChoices, bots.UnknownNames(), clitext.CmdParamBotUnknown)
	setChoices(reg, clitext.ParamChoices, bots.TriggerNames(), clitext.CommandHelpKey([]string{familyBot, "set"}), clitext.CmdParamBotAnswersTo)
	setChoices(reg, clitext.ParamChoices, connectors.AccessNames(), clitext.ConnectorHelpKey(connectorcmd.VerbGrant), clitext.CmdParamConnectorAccess, clitext.CmdParamConnectorAgents)
	setChoices(reg, clitext.ParamChoices, checkpointcmd.ScopeNames(), clitext.CmdParamSessionRewindWhat)
	setChoices(reg, clitext.ParamChoices, connection.LevelNames(), clitext.CmdParamConnectionAccess)
	setChoices(reg, clitext.ParamChoices, sessionforge.IssueStates(), clitext.CmdParamSessionIssueState)
	setChoices(reg, clitext.ParamChoices, mcpcmd.ToolRuleNames(), clitext.CmdParamMCPRule)
	setChoices(reg, clitext.ParamChoices, mcpcmd.LoadingNames(), clitext.CmdParamMCPMode)
	setChoices(reg, clitext.ParamChoices, mcp.Transports(), clitext.CmdParamMCPTransport)
	setChoices(reg, clitext.ParamChoices, sessioncmd.HandoffWords(), clitext.CmdParamSessionSwitchHandoff)
	setChoices(reg, clitext.ParamChoices, terminalcmd.SetupToneNames(), clitext.CommandHelpKey(terminalcmd.SetupCheckPath()))
	setChoices(reg, clitext.ParamModes, approval.ModeNames(), clitext.CommandHelpKey([]string{familyApprove, "mode"}), clitext.CommandHelpKey([]string{familySession, "set-mode"}), clitext.CmdParamSessionCreateApprovals)
	setSyntax(reg, clitext.ParamModes, clitext.Pipes(approval.ModeNames()), clitext.CmdParamApproveModeMode, clitext.CmdParamSessionSetModeMode)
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
