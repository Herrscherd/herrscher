package mcpcmd

import (
	"fmt"
	"slices"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/mcp"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpregistry"
	"github.com/Herrscherd/herrscher/core/internal/oauthflow"
	"github.com/Herrscherd/herrscher/core/internal/obs"
)

func (c commands) prompt() mcpregistry.Prompt {
	return mcpregistry.Prompt{
		Pages: oauthflow.Pages{Success: c.phrase(clitext.MCPConnectPageSuccess, nil), Failure: c.phrase(clitext.MCPConnectPageFailure, nil)},
		Link: func(address string) {
			obs.LogWriteFailure(fmt.Fprintln(c.Links, c.phrase(clitext.MCPConnectLink, clitext.Params{clitext.ParamLink: address})))
		},
	}
}

func (c commands) replyStarted(server mcp.Record, err error) (contracts.Result, error) {
	if err != nil {
		return contracts.Result{}, c.explain(err)
	}
	text := c.text()
	return contracts.DataResult(text.Text(clitext.MCPRestarted, clitext.Params{clitext.ParamName: server.Name, clitext.ParamStatus: statusText(text, server.Status)})), nil
}

func toolRuleText(text *clitext.Translator, server mcp.Record, tool string) string {
	params := clitext.Params{clitext.ParamName: server.Name, clitext.ParamTool: tool}
	reply := text.Text(clitext.MCPToolRuleSet, clitext.Params{clitext.ParamName: server.Name, clitext.ParamTool: tool, clitext.ParamRule: string(server.ToolRules[tool])})
	switch {
	case server.Weight == nil:
		return reply + "\n" + text.Text(clitext.MCPToolRuleUnverified, params)
	case len(server.Tools) > 0 && !slices.ContainsFunc(server.Tools, func(info mcp.ToolInfo) bool { return info.Name == tool }):
		return reply + "\n" + text.Text(clitext.MCPToolRuleUndeclared, params)
	}
	return reply
}

func enabledText(text *clitext.Translator, server string, target mcpregistry.Target) string {
	switch {
	case target.Agent != "":
		return text.Text(clitext.MCPEnabledAgent, clitext.Params{clitext.ParamName: server, clitext.ParamAgent: target.Agent})
	case target.Session != "":
		return text.Text(clitext.MCPEnabledSession, clitext.Params{clitext.ParamName: server, clitext.ParamSession: target.Session})
	case target.Default:
		return text.Text(clitext.MCPEnabledDefault, clitext.Params{clitext.ParamName: server})
	}
	return text.Text(clitext.MCPEnabled, clitext.Params{clitext.ParamName: server})
}

func disabledText(text *clitext.Translator, server string, target mcpregistry.Target) string {
	switch {
	case target.Agent != "":
		return text.Text(clitext.MCPDisabledAgent, clitext.Params{clitext.ParamName: server, clitext.ParamAgent: target.Agent})
	case target.Session != "":
		return text.Text(clitext.MCPDisabledSession, clitext.Params{clitext.ParamName: server, clitext.ParamSession: target.Session})
	case target.Default:
		return text.Text(clitext.MCPDisabledDefault, clitext.Params{clitext.ParamName: server})
	}
	return text.Text(clitext.MCPDisabled, clitext.Params{clitext.ParamName: server})
}
