package clitext

// Keys of the MCP header verb, which the headers helper of a claude session runs.
const (
	CmdHelpMCPHeader         = "cli.help.cmd.mcp.header"
	CmdParamMCPHeaderSession = "cli.help.param.mcp.header.session"
)

func mcpHeaderKeys() map[Key][]string {
	return map[Key][]string{
		CmdHelpMCPHeader:         nil,
		CmdParamMCPHeaderSession: nil,
	}
}
