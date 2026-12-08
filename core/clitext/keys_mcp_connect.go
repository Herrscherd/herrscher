package clitext

const (
	// CmdHelpMCPConnect is the help key of the MCP connect command.
	CmdHelpMCPConnect = "cli.help.cmd.mcp.connect"
	// MCPConnectLink is the line that shows the authorization link.
	MCPConnectLink = "cli.mcp.connect.link"
	// MCPConnectPageSuccess is the browser page of a sign in that succeeded.
	MCPConnectPageSuccess = "cli.mcp.connect.page_success"
	// MCPConnectPageFailure is the browser page of a sign in that failed.
	MCPConnectPageFailure = "cli.mcp.connect.page_failure"
	// MCPErrConnectNotRemote is the refusal of a server that is not remote.
	MCPErrConnectNotRemote = "cli.mcp.error.connect_not_remote"
	// MCPErrConnectInsecure is the refusal of an endpoint that is not https.
	MCPErrConnectInsecure = "cli.mcp.error.connect_insecure"
	// MCPErrConnectNoMetadata is the refusal of a server without protected resource metadata.
	MCPErrConnectNoMetadata = "cli.mcp.error.connect_no_metadata"
	// MCPErrConnectNoAuthServer is the refusal of a server that names no authorization server.
	MCPErrConnectNoAuthServer = "cli.mcp.error.connect_no_auth_server"
	// MCPErrConnectNoPKCE is the refusal of an authorization server without PKCE S256.
	MCPErrConnectNoPKCE = "cli.mcp.error.connect_no_pkce"
	// MCPErrConnectNoRegistration is the refusal of an authorization server without dynamic registration.
	MCPErrConnectNoRegistration = "cli.mcp.error.connect_no_registration"
	// MCPErrConnectConfidential is the refusal of a registration that returned a client secret.
	MCPErrConnectConfidential = "cli.mcp.error.connect_confidential"
	// MCPErrConnectRegistration is the refusal of a dynamic client registration.
	MCPErrConnectRegistration = "cli.mcp.error.connect_registration"
	// MCPErrConnectUnreachable is the error of an authorization server that could not be reached.
	MCPErrConnectUnreachable = "cli.mcp.error.connect_unreachable"
	// MCPErrConnectRefused is the error of a request the server refused.
	MCPErrConnectRefused = "cli.mcp.error.connect_refused"
	// MCPErrConnectFailed is the generic error of a failed sign in.
	MCPErrConnectFailed = "cli.mcp.error.connect_failed"
	// MCPErrConnectForbidden is the refusal of a sign in the owner may not make.
	MCPErrConnectForbidden = "cli.mcp.error.connect_forbidden"
	// MCPErrConnectBusy is the refusal of a sign in while another one runs.
	MCPErrConnectBusy = "cli.mcp.error.connect_busy"
	// MCPErrConnectLoopback is the refusal of a callback that is not the loopback.
	MCPErrConnectLoopback = "cli.mcp.error.connect_loopback"
	// MCPErrConnectOtherOwner is the refusal to connect a server that another person owns.
	MCPErrConnectOtherOwner = "cli.mcp.error.connect_other_owner"
	// MCPErrOAuthExpired is the error of an OAuth server whose sign in must be done again.
	MCPErrOAuthExpired = "cli.mcp.error.oauth_expired"
	// MCPErrOAuthUnavailable is the error of an OAuth server whose provider did not answer.
	MCPErrOAuthUnavailable = "cli.mcp.error.oauth_unavailable"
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
		MCPErrConnectOtherOwner:     {ParamName},
		MCPErrOAuthExpired:          {ParamName},
		MCPErrOAuthUnavailable:      {ParamName},
	}
}
