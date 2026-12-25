package host

import (
	"context"
	"errors"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/modelcatalog"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/accounts"
	"github.com/Herrscherd/herrscher/core/declaration"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/keyproxy"
)

const (
	proxyHomeDir  = "herrscher-proxy"
	proxyDirMode  = 0o700
	proxyFileMode = 0o600
)

func providerByVendor(vendor string) (string, bool) {
	gateway, ok := declaration.Gateway(vendor)
	return gateway.Provider, ok && gateway.Provider != ""
}

func accountRoot(messages *clitext.Messages, req BackendRequest) (string, error) {
	if req.AccountRoot != "" {
		return req.AccountRoot, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", messages.CausedFailure(i18n.English, err, clitext.AccountHome, nil)
	}
	return accounts.DefaultRoot(home), nil
}

func accountStore(messages *clitext.Messages, req BackendRequest) (accounts.Store, error) {
	root, err := accountRoot(messages, req)
	if err != nil {
		return accounts.Store{}, err
	}
	return accounts.Store{Root: root}, nil
}

func sessionEnv(ctx context.Context, messages *clitext.Messages, req BackendRequest, vendor string, route modelRoute) (map[string]string, func(), error) {
	if len(route.env) > 0 {
		return route.env, route.lease(), nil
	}
	if env, release, found, err := connectionTokenEnv(ctx, messages, req, vendor); found || err != nil {
		return env, release, err
	}
	return accountEnv(ctx, messages, req, vendor)
}

func accountEnv(ctx context.Context, messages *clitext.Messages, req BackendRequest, vendor string) (map[string]string, func(), error) {
	env := make(map[string]string)
	store, err := accountStore(messages, req)
	if err != nil {
		return nil, noRelease, err
	}
	_, profileDir, err := store.Resolve(req.Account, vendor)
	if err != nil {
		return nil, noRelease, err
	}
	if profileDir != "" {
		profileVars, profileErr := declaration.ProfileEnv(vendor, profileDir)
		if profileErr != nil {
			return nil, noRelease, profileErr
		}
		mergeInto(env, profileVars)
	}
	provider, known := providerByVendor(vendor)
	if req.Keys == nil || !known {
		return env, noRelease, nil
	}
	upstream, configured := req.Keys.Provider(provider)
	if !configured {
		return env, noRelease, nil
	}
	grant, err := req.Keys.Grant(upstream, daemonLease(connection.ProviderID(provider), relayOwner{Session: req.Session, Person: req.Person}))
	if err != nil {
		return nil, noRelease, err
	}
	if preparer, routed := declaration.Route(vendor); routed && profileDir != "" {
		proxyEnv, proxyErr := gatewayProfileEnv(ctx, messages, preparer, vendor, profileDir, grant)
		if proxyErr != nil {
			grant.Release()
			return nil, noRelease, proxyErr
		}
		return proxyEnv, grant.Release, nil
	}
	mergeInto(env, proxyEnvFor(vendor, grant))
	return env, grant.Release, nil
}

func noRelease() {}

func proxyEnvFor(vendor string, grant keyproxy.Grant) map[string]string {
	gateway, _ := declaration.Gateway(vendor)
	return map[string]string{gateway.BaseURLEnv: grant.BaseURL + gateway.BaseURLSuffix, gateway.TokenEnv: grant.Token}
}

func gatewayProfileEnv(ctx context.Context, messages *clitext.Messages, preparer contracts.GatewayPreparer, vendor, profileDir string, grant keyproxy.Grant) (map[string]string, error) {
	gateway, _ := declaration.Gateway(vendor)
	sessionDir := filepath.Join(profileDir, proxyHomeDir)
	if err := makeProxyHome(messages, profileDir); err != nil {
		return nil, err
	}
	preparation, err := preparer.PrepareGateway(ctx, contracts.GatewayRoute{BaseURL: grant.BaseURL + gateway.BaseURLSuffix, Token: grant.Token, SessionDir: sessionDir})
	if err != nil {
		return nil, messages.CausedFailure(i18n.English, err, clitext.AccountGatewayPrepare, nil)
	}
	env, err := contracts.ApplyGatewayPreparation(sessionDir, preparation, nil)
	if err != nil {
		return nil, messages.CausedFailure(i18n.English, err, clitext.AccountGatewayApply, nil)
	}
	return env, nil
}

func makeProxyHome(messages *clitext.Messages, profileDir string) error {
	root, err := os.OpenRoot(profileDir)
	if err != nil {
		return messages.CausedFailure(i18n.English, err, clitext.AccountProfileOpen, nil)
	}
	defer obs.CloseRead(root)
	if mkErr := root.Mkdir(proxyHomeDir, proxyDirMode); mkErr != nil && !errors.Is(mkErr, fs.ErrExist) {
		return messages.CausedFailure(i18n.English, mkErr, clitext.AccountProxyHomeCreate, nil)
	}
	info, err := root.Lstat(proxyHomeDir)
	if err != nil {
		return messages.CausedFailure(i18n.English, err, clitext.AccountProxyHomeCreate, nil)
	}
	if !info.IsDir() {
		return messages.CausedFailure(i18n.English, contracts.ErrGatewayPreparationPath, clitext.AccountProxyHomeCreate, nil)
	}
	return nil
}

func mergeInto(dst, src map[string]string) {
	for key, value := range src {
		dst[key] = value
	}
}

func persistedSessions(messages *clitext.Messages) ([]state.Session, error) {
	persisted, err := state.ReadState(DefaultStatePath())
	if err != nil {
		return nil, messages.CausedFailure(i18n.English, err, clitext.SessionRead, nil)
	}
	return persisted.SnapshotSessions(), nil
}

// ProfileUsers lists the persisted sessions using a profile, following the vendor default when isDefault.
func ProfileUsers(owner *clitext.Messages, vendor, name string, isDefault bool) ([]string, error) {
	sessions, err := persistedSessions(owner)
	if err != nil {
		return nil, err
	}
	return profileUsers(sessions, vendor, name, isDefault), nil
}

func profileUsers(sessions []state.Session, vendor, name string, isDefault bool) []string {
	var names []string
	for index := range sessions {
		session := &sessions[index]
		if !usesLocalAccounts(session, vendor) {
			continue
		}
		if session.Account == name || (isDefault && session.Account == "") {
			names = append(names, session.Name)
		}
	}
	return names
}

// ResumingSessions lists the sessions of vendor resuming under the vendor default.
func ResumingSessions(owner *clitext.Messages, vendor string) ([]string, error) {
	sessions, err := persistedSessions(owner)
	if err != nil {
		return nil, err
	}
	return resumingUnder(sessions, vendor), nil
}

func resumingUnder(sessions []state.Session, vendor string) []string {
	var names []string
	for index := range sessions {
		session := &sessions[index]
		if usesLocalAccounts(session, vendor) && session.Account == "" && session.ResumeToken != "" {
			names = append(names, session.Name)
		}
	}
	return names
}

func usesLocalAccounts(session *state.Session, vendor string) bool {
	return session.Vendor == vendor && session.Host == ""
}

const neubloxKeyName = "neublox"

func spawnEnvVia(messages *clitext.Messages, entry modelcatalog.Entry, getenv func(string) string, keys *keyproxy.Proxy, owner relayOwner) (map[string]string, func(), error) {
	if entry.Route != contracts.RouteGateway || keys == nil {
		env, err := spawnEnvFor(messages, entry, getenv)
		return env, noRelease, err
	}
	creds, err := loadGatewayCreds(getenv)
	if err != nil {
		return nil, noRelease, messages.CausedFailure(i18n.English, err, clitext.GatewayModel, map[string]any{clitext.ParamModel: entry.ID})
	}
	env := gatewayEnvFor(entry.Vendor, creds, entry.Arg)
	if len(env) == 0 {
		return nil, noRelease, &modelNotRedirectableError{Model: entry.ID, Backend: entry.Vendor}
	}
	upstream, err := url.Parse(creds.BaseURL())
	if err != nil {
		return nil, noRelease, messages.CausedFailure(i18n.English, err, clitext.GatewayBaseURL, nil)
	}
	route := keyproxy.SecretRoute(upstream, gatewayAuthStyle(entry.Vendor), keyproxy.NewSecret(neubloxKeyName, creds.Token()))
	grant, err := keys.Grant(route, daemonLease(connectionGatewayPrefix+entry.Vendor, owner))
	if err != nil {
		return nil, noRelease, messages.CausedFailure(i18n.English, err, clitext.GatewayKeyProxy, nil)
	}
	return gatewayEnvThroughProxy(entry.Vendor, env, grant), grant.Release, nil
}

func gatewayAuthStyle(vendor string) keyproxy.AuthStyle {
	gateway, _ := declaration.Gateway(vendor)
	return keyproxy.AuthStyleOf(gateway.Auth)
}

func gatewayEnvThroughProxy(vendor string, env map[string]string, grant keyproxy.Grant) map[string]string {
	gateway, _ := declaration.Gateway(vendor)
	env[gateway.BaseURLEnv] = grant.BaseURL
	env[gateway.TokenEnv] = grant.Token
	return env
}
