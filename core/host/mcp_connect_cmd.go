package host

import (
	"context"
	"errors"
	"fmt"
	"os"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/manager"
	"github.com/Herrscherd/herrscher/core/internal/mcpauth"
	"github.com/Herrscherd/herrscher/core/internal/mcpregistry"
	"github.com/Herrscherd/herrscher/core/internal/oauthflow"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const verbMCPConnect = "connect"

func (r mcpRegistry) connectVerb() (contracts.Cmd, error) {
	return contracts.New(nsMCP, verbMCPConnect).Bound(mcpSignInWait+manager.MCPOperationTimeout).Access(nsMCP, contracts.LevelWrite).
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
	if effectiveOwner(record) != state.LocalPersonID {
		return "", r.fail(nil, clitext.MCPErrConnectOtherOwner, clitext.Params{clitext.ParamName: name})
	}
	if err := mcpauth.CheckServerURL(record.URL); err != nil {
		return "", r.connectFailure(err)
	}
	meta, err := mcpauth.Discover(ctx, r.keeper.Client(), record.URL)
	if err != nil {
		return "", r.connectFailure(err)
	}
	clientID, err := mcpauth.Register(ctx, r.keeper.Client(), meta)
	if err != nil {
		return "", r.connectFailure(err)
	}
	tokens, err := oauthflow.Authorize(ctx, oauthflow.Request{
		Endpoint: contracts.OAuthEndpoint{AuthURL: meta.AuthURL, TokenURL: meta.TokenURL, ClientID: clientID},
		Pages: oauthflow.Pages{
			Success: r.text().Text(clitext.MCPConnectPageSuccess, nil),
			Failure: r.text().Text(clitext.MCPConnectPageFailure, nil),
		},
		Link:     r.linkTo,
		Client:   r.keeper.Client(),
		Gate:     r.signIn,
		Resource: meta.Resource,
	})
	if err != nil {
		return "", r.connectFailure(err)
	}
	if _, err := r.store.UpdateMCPServer(name, func(server *state.MCPServer) {
		server.OAuth = &state.MCPOAuth{AuthURL: meta.AuthURL, TokenURL: meta.TokenURL, ClientID: clientID, Resource: meta.Resource}
		server.Owner = state.LocalPersonID
		server.Status, server.Cause, server.Journal = state.MCPPending, "", ""
	}); err != nil {
		return "", err
	}
	if err := r.keeper.SaveTokens(ctx, name, tokens); err != nil {
		return "", r.vaultFailure(err)
	}
	out, restartErr := r.restart(ctx, input)
	if restartErr != nil {
		return out, restartErr
	}
	r.signIns.signalConnected(state.LocalPersonID)
	return out, nil
}

func (r mcpRegistry) printLink(link string) {
	fmt.Fprintln(os.Stderr, r.text().Text(clitext.MCPConnectLink, clitext.Params{clitext.ParamLink: link}))
}

func (r mcpRegistry) connectFailure(err error) error {
	return r.fail(err, connectErrorKey(err), clitext.Params{})
}

func (r mcpRegistry) signInFailure(err error, name string) error {
	params := clitext.Params{clitext.ParamName: name}
	switch {
	case mcpregistry.NeedsSignIn(err):
		if markErr := mcpregistry.MarkSignInNeeded(r.store, name); markErr != nil {
			return r.fail(errors.Join(err, markErr), clitext.MCPErrOAuthExpired, params)
		}
		return r.fail(err, clitext.MCPErrOAuthExpired, params)
	case mcpregistry.ProviderUnavailable(err):
		return r.fail(err, clitext.MCPErrOAuthUnavailable, params)
	}
	return r.vaultFailure(err)
}

func connectErrorKey(err error) clitext.Key {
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
