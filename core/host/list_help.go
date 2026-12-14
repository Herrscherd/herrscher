package host

import (
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/language"
)

func addListHelp(reg *cli.Registry) {
	languages := clitext.Params{clitext.ParamChoices: clitext.Choices(language.Settings())}
	rules := clitext.Params{clitext.ParamChoices: clitext.Choices(agent.ReplyRuleNames())}
	access := clitext.Params{clitext.ParamChoices: clitext.Choices(connectors.AccessNames())}
	whats := clitext.Params{clitext.ParamChoices: clitext.Choices(whatValues())}
	reg.SetHelpParams(clitext.CmdHelpSessionLang, languages)
	reg.SetHelpParams(clitext.CmdParamSessionLangLang, languages)
	reg.SetHelpParams(clitext.CmdParamSetLangLang, languages)
	reg.SetHelpParams(clitext.CmdHelpAgentSetReply, rules)
	reg.SetHelpParams(clitext.CmdParamAgentSetReplyRule, rules)
	reg.SetHelpParams(clitext.CmdHelpConnectorGrant, access)
	reg.SetHelpParams(clitext.CmdParamConnectorAccess, access)
	reg.SetHelpParams(clitext.CmdParamConnectorAgents, access)
	reg.SetHelpParams(clitext.CmdParamSessionRewindWhat, whats)
}

func listParamsOf(key clitext.Key) clitext.Params {
	switch key {
	case clitext.HostFaultUnsupportedLang:
		return clitext.Params{clitext.ParamChoices: clitext.Choices(language.Settings())}
	case clitext.Key("cli.host.fault.risk_unreadable"):
		return clitext.Params{clitext.ParamChoices: clitext.Choices(riskNames())}
	case clitext.Key("cli.host.fault.what_invalid"):
		return clitext.Params{clitext.ParamChoices: clitext.Choices(whatValues())}
	}
	return nil
}
