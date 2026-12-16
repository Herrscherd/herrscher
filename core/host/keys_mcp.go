package host

const (
	msgMcpHeaderInsecure        messageKey = "mcp.header_insecure"
	msgMcpHeaderNotYours        messageKey = "mcp.header_not_yours"
	msgMcpHeaderUnauthenticated messageKey = "mcp.header_unauthenticated"
	msgMcpHeaderUnavailable     messageKey = "mcp.header_unavailable"
	msgMcpRelayInsecureRedirect messageKey = "mcp.relay_insecure_redirect"
	msgMcpRelayStalled          messageKey = "mcp.relay_stalled"
	msgMcpRelayStatus           messageKey = "mcp.relay_status"
	msgMcpRelayTooLarge         messageKey = "mcp.relay_too_large"
	msgMcpRelayTooManyRedirects messageKey = "mcp.relay_too_many_redirects"
	msgMcpRelayUnauthorized     messageKey = "mcp.relay_unauthorized"
	msgMcpRelayUnparsable       messageKey = "mcp.relay_unparsable"
	msgMcpRelayUnreachable      messageKey = "mcp.relay_unreachable"
)
