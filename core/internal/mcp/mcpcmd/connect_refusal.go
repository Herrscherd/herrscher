package mcpcmd

import (
	"errors"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpauth"
	"github.com/Herrscherd/herrscher/core/internal/oauthflow"
)

func connectKey(err error) clitext.Key {
	switch {
	case errors.Is(err, oauthflow.ErrForbiddenAddress):
		return clitext.MCPErrConnectForbidden
	case errors.Is(err, mcpauth.ErrInsecureEndpoint), errors.Is(err, mcpauth.ErrInsecureServer), errors.Is(err, oauthflow.ErrInsecureRedirect):
		return clitext.MCPErrConnectInsecure
	case errors.Is(err, mcpauth.ErrNoResourceMetadata):
		return clitext.MCPErrConnectNoMetadata
	case errors.Is(err, mcpauth.ErrNoAuthServer), errors.Is(err, mcpauth.ErrNoAuthMetadata):
		return clitext.MCPErrConnectNoAuthServer
	case errors.Is(err, mcpauth.ErrNoPKCE):
		return clitext.MCPErrConnectNoPKCE
	case errors.Is(err, mcpauth.ErrNoRegistration):
		return clitext.MCPErrConnectNoRegistration
	case errors.Is(err, mcpauth.ErrConfidentialClient):
		return clitext.MCPErrConnectConfidential
	case errors.Is(err, mcpauth.ErrRegistrationRefused):
		return clitext.MCPErrConnectRegistration
	case errors.Is(err, oauthflow.ErrFlowBusy):
		return clitext.MCPErrConnectBusy
	case errors.Is(err, oauthflow.ErrLoopbackBusy):
		return clitext.MCPErrConnectLoopback
	case errors.Is(err, mcpauth.ErrDiscoveryFailed), errors.Is(err, oauthflow.ErrProviderUnavailable):
		return clitext.MCPErrConnectUnreachable
	case errors.Is(err, oauthflow.ErrProviderRefused), errors.Is(err, oauthflow.ErrFlowLate):
		return clitext.MCPErrConnectRefused
	}
	return clitext.MCPErrConnectFailed
}
