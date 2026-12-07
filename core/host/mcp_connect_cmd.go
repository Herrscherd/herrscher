package host

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/mcpauth"
	"github.com/Herrscherd/herrscher/core/internal/mcpregistry"
	"github.com/Herrscherd/herrscher/core/internal/oauthflow"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/tlspolicy"
)

const (
	verbMCPConnect    = "connect"
	mcpConnectTimeout = 30 * time.Second
)

var mcpSignInGate oauthflow.Gate

func (r mcpRegistry) connectVerb() contracts.Cmd {
	return contracts.New(nsMCP, verbMCPConnect).
		Help(clitext.CmdHelpMCPConnect).
		ValueParam(paramName, clitext.CmdParamMCPName, false).
		Do(func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
			return cli.Data(r.connect(ctx, input))
		})
}

func (r mcpRegistry) connect(ctx context.Context, input contracts.Input) (string, error) {
	name := mcpNameOf(input)
	if name == "" {
		return "", r.fail(nil, clitext.MCPErrNoName, nil)
	}
	record, ok := r.store.FindMCPServer(name)
	if !ok {
		return "", r.unknown(name)
	}
	if record.URL == "" {
		return "", r.fail(nil, clitext.MCPErrConnectNotRemote, clitext.Params{clitext.ParamName: name})
	}
	client := &http.Client{Timeout: mcpConnectTimeout, Transport: tlspolicy.ThirdPartyTransport()}
	meta, err := mcpauth.Discover(ctx, client, record.URL)
	if err != nil {
		return "", r.connectFailure(err, name)
	}
	clientID, err := mcpauth.Register(ctx, client, meta)
	if err != nil {
		return "", r.connectFailure(err, name)
	}
	tokens, err := oauthflow.Authorize(ctx, oauthflow.Request{
		Endpoint: contracts.OAuthEndpoint{AuthURL: meta.AuthURL, TokenURL: meta.TokenURL, ClientID: clientID},
		Pages: oauthflow.Pages{
			Success: r.text().Text(clitext.MCPConnectPageSuccess, nil),
			Failure: r.text().Text(clitext.MCPConnectPageFailure, nil),
		},
		Link: func(link string) {
			fmt.Fprintln(os.Stderr, r.text().Text(clitext.MCPConnectLink, clitext.Params{clitext.ParamLink: link}))
		},
		Client:   client,
		Gate:     &mcpSignInGate,
		Resource: meta.Resource,
	})
	if err != nil {
		return "", r.connectFailure(err, name)
	}
	if err := (oauthflow.VaultStore{Dir: r.dir}).Save(ctx, mcpregistry.OAuthSlot(name), tokens); err != nil {
		return "", r.vaultFailure(err)
	}
	if _, err := r.store.UpdateMCPServer(name, func(server *state.MCPServer) {
		server.OAuth = &state.MCPOAuth{AuthURL: meta.AuthURL, TokenURL: meta.TokenURL, ClientID: clientID, Resource: meta.Resource}
		server.Owner = state.LocalPersonID
		server.Status, server.Cause, server.Journal = state.MCPPending, "", ""
	}); err != nil {
		return "", err
	}
	return r.restart(ctx, input)
}

func (r mcpRegistry) connectFailure(err error, name string) error {
	key := connectErrorKey(err)
	return r.fail(err, key, clitext.Params{clitext.ParamName: name})
}

func connectErrorKey(err error) clitext.Key {
	switch {
	case errors.Is(err, mcpauth.ErrInsecureEndpoint):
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
	case errors.Is(err, mcpauth.ErrDiscoveryFailed), errors.Is(err, oauthflow.ErrProviderUnavailable):
		return clitext.MCPErrConnectUnreachable
	case errors.Is(err, oauthflow.ErrProviderRefused), errors.Is(err, oauthflow.ErrFlowLate):
		return clitext.MCPErrConnectRefused
	}
	return clitext.MCPErrConnectFailed
}
