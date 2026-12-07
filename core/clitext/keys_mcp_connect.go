package clitext

// Keys of the MCP connect command, which signs a URL server in through OAuth.
const (
	CmdHelpMCPConnect           = "cli.help.cmd.mcp.connect"
	MCPConnectLink              = "cli.mcp.connect.link"
	MCPConnectPageSuccess       = "cli.mcp.connect.page_success"
	MCPConnectPageFailure       = "cli.mcp.connect.page_failure"
	MCPErrConnectNotRemote      = "cli.mcp.error.connect_not_remote"
	MCPErrConnectInsecure       = "cli.mcp.error.connect_insecure"
	MCPErrConnectNoMetadata     = "cli.mcp.error.connect_no_metadata"
	MCPErrConnectNoAuthServer   = "cli.mcp.error.connect_no_auth_server"
	MCPErrConnectNoPKCE         = "cli.mcp.error.connect_no_pkce"
	MCPErrConnectNoRegistration = "cli.mcp.error.connect_no_registration"
	MCPErrConnectConfidential   = "cli.mcp.error.connect_confidential"
	MCPErrConnectRegistration   = "cli.mcp.error.connect_registration"
	MCPErrConnectUnreachable    = "cli.mcp.error.connect_unreachable"
	MCPErrConnectRefused        = "cli.mcp.error.connect_refused"
	MCPErrConnectFailed         = "cli.mcp.error.connect_failed"
	MCPErrConnectForbidden      = "cli.mcp.error.connect_forbidden"
	MCPErrConnectBusy           = "cli.mcp.error.connect_busy"
	MCPErrConnectLoopback       = "cli.mcp.error.connect_loopback"
	MCPErrOAuthExpired          = "cli.mcp.error.oauth_expired"
	MCPErrOAuthUnavailable      = "cli.mcp.error.oauth_unavailable"
)

func mcpConnectKeys() map[Key][]string {
	return map[Key][]string{
		CmdHelpMCPConnect:           nil,
		MCPConnectLink:              {ParamLink},
		MCPConnectPageSuccess:       nil,
		MCPConnectPageFailure:       nil,
		MCPErrConnectNotRemote:      {ParamName},
		MCPErrConnectInsecure:       nil,
		MCPErrConnectNoMetadata:     nil,
		MCPErrConnectNoAuthServer:   nil,
		MCPErrConnectNoPKCE:         nil,
		MCPErrConnectNoRegistration: nil,
		MCPErrConnectConfidential:   nil,
		MCPErrConnectRegistration:   nil,
		MCPErrConnectUnreachable:    nil,
		MCPErrConnectRefused:        nil,
		MCPErrConnectFailed:         nil,
		MCPErrConnectForbidden:      nil,
		MCPErrConnectBusy:           nil,
		MCPErrConnectLoopback:       nil,
		MCPErrOAuthExpired:          {ParamName},
		MCPErrOAuthUnavailable:      {ParamName},
	}
}
