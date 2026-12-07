package clitext

const (
	// CmdHelpMCPHeader is the help key of the MCP header verb.
	CmdHelpMCPHeader = "cli.help.cmd.mcp.header"
	// CmdParamMCPHeaderSession is the help key of the session parameter of the MCP header verb.
	CmdParamMCPHeaderSession = "cli.help.param.mcp.header.session"
	// CmdParamMCPHeaderRenew is the help key of the renew parameter of the MCP header verb.
	CmdParamMCPHeaderRenew = "cli.help.param.mcp.header.renew"
	// MCPErrSessionName is the refusal of a session whose name cannot name its MCP configuration file.
	MCPErrSessionName = "cli.mcp.error.session_name"
	// MCPErrRelayArgs is the usage error of a relay started without its server name or upstream URL.
	MCPErrRelayArgs = "cli.mcp.error.relay_args"
)

func mcpHeaderKeys() map[Key][]string {
	return map[Key][]string{
		CmdHelpMCPHeader:         nil,
		CmdParamMCPHeaderSession: nil,
		CmdParamMCPHeaderRenew:   nil,
		MCPErrSessionName:        nil,
		MCPErrRelayArgs:          nil,
	}
}
