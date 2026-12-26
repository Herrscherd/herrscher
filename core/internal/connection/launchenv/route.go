package launchenv

import (
	"net/url"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/declaration"
	"github.com/Herrscherd/herrscher/core/keyproxy"
)

const (
	gatewayKeyName          = "neublox"
	gatewayConnectionPrefix = "gateway:"
)

// Model is the model a session starts on: the backend that serves it, the argument that names it there, and whether it answers through the model gateway.
type Model struct {
	ID      string
	Vendor  string
	Arg     string
	Gateway bool
}

// Route gives the credentials of the model gateway to a model that answers through it, and nothing to any other. The key proxy, when it runs, lends a token in place of the shared one.
func (e *Environment) Route(model Model) (Access, error) {
	if !model.Gateway {
		return Access{}, nil
	}
	creds, err := e.needs.Gateway()
	if err != nil {
		return Access{}, e.needs.Messages.CausedFailure(i18n.English, err, clitext.GatewayModel, clitext.Params{clitext.ParamModel: model.ID})
	}
	gateway, declared := declaration.Gateway(model.Vendor)
	if !declared {
		return Access{}, &NotRedirectableError{Model: model.ID, Backend: model.Vendor}
	}
	env := make(map[string]string)
	if gateway.ModelEnv != "" {
		env[gateway.ModelEnv] = model.Arg
	}
	if e.needs.Keys == nil {
		env[gateway.BaseURLEnv], env[gateway.TokenEnv] = creds.BaseURL(), creds.Token()
		return Access{Env: env}, nil
	}
	secret := keyproxy.NewSecret(gatewayKeyName, creds.Token())
	grant, err := e.grant(creds.BaseURL(), keyproxy.AuthStyleOf(gateway.Auth), secret, e.lease(gatewayConnectionPrefix+model.Vendor, contracts.LevelWrite))
	if err != nil {
		return Access{}, err
	}
	env[gateway.BaseURLEnv], env[gateway.TokenEnv] = grant.BaseURL, grant.Token
	return Access{Env: env, release: grant.Release}, nil
}

func (e *Environment) grant(baseURL string, auth keyproxy.AuthStyle, secret keyproxy.Secret, lease keyproxy.Lease) (keyproxy.Grant, error) {
	upstream, err := url.Parse(baseURL)
	if err != nil {
		return keyproxy.Grant{}, e.needs.Messages.CausedFailure(i18n.English, err, clitext.GatewayBaseURL, nil)
	}
	grant, err := e.needs.Keys.Grant(keyproxy.SecretRoute(upstream, auth, secret), lease)
	if err != nil {
		return keyproxy.Grant{}, e.needs.Messages.CausedFailure(i18n.English, err, clitext.GatewayKeyProxy, nil)
	}
	return grant, nil
}
