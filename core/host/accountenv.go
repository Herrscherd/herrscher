package host

import (
	"context"
	"errors"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/accounts"
	"github.com/Herrscherd/herrscher/core/declaration"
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

func accountRoot(messages *hostMessages, req BackendRequest) (string, error) {
	if req.AccountRoot != "" {
		return req.AccountRoot, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", wrapHost(messages, err, "account.home", nil)
	}
	return accounts.DefaultRoot(home), nil
}

func accountStore(messages *hostMessages, req BackendRequest) (accounts.Store, error) {
	root, err := accountRoot(messages, req)
	if err != nil {
		return accounts.Store{}, err
	}
	return accounts.Store{Root: root}, nil
}

func sessionEnv(ctx context.Context, messages *hostMessages, req BackendRequest, vendor string, route modelRoute) (map[string]string, func(), error) {
	if len(route.env) > 0 {
		return route.env, route.lease(), nil
	}
	if env, found, err := connectionTokenEnv(ctx, messages, req, vendor); found || err != nil {
		return env, noRelease, err
	}
	return accountEnv(ctx, messages, req, vendor)
}

func accountEnv(ctx context.Context, messages *hostMessages, req BackendRequest, vendor string) (map[string]string, func(), error) {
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
	lease, err := relayLease(connectionProviderPrefix+provider, relayOwner{Session: req.Session, Person: req.Person, Shares: req.Shares})
	if err != nil {
		return nil, noRelease, err
	}
	grant, err := req.Keys.Grant(upstream, lease)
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

func gatewayProfileEnv(ctx context.Context, messages *hostMessages, preparer contracts.GatewayPreparer, vendor, profileDir string, grant keyproxy.Grant) (map[string]string, error) {
	gateway, _ := declaration.Gateway(vendor)
	sessionDir := filepath.Join(profileDir, proxyHomeDir)
	if err := makeProxyHome(messages, profileDir); err != nil {
		return nil, err
	}
	preparation, err := preparer.PrepareGateway(ctx, contracts.GatewayRoute{BaseURL: grant.BaseURL + gateway.BaseURLSuffix, Token: grant.Token, SessionDir: sessionDir})
	if err != nil {
		return nil, wrapHost(messages, err, "account.gateway_prepare", nil)
	}
	env, err := contracts.ApplyGatewayPreparation(sessionDir, preparation, nil)
	if err != nil {
		return nil, wrapHost(messages, err, "account.gateway_apply", nil)
	}
	return env, nil
}

func makeProxyHome(messages *hostMessages, profileDir string) error {
	root, err := os.OpenRoot(profileDir)
	if err != nil {
		return wrapHost(messages, err, "account.profile_open", nil)
	}
	defer closeRead(root)
	if mkErr := root.Mkdir(proxyHomeDir, proxyDirMode); mkErr != nil && !errors.Is(mkErr, fs.ErrExist) {
		return wrapHost(messages, mkErr, "account.proxy_home_create", nil)
	}
	info, err := root.Lstat(proxyHomeDir)
	if err != nil {
		return wrapHost(messages, err, "account.proxy_home_create", nil)
	}
	if !info.IsDir() {
		return wrapHost(messages, contracts.ErrGatewayPreparationPath, "account.proxy_home_create", nil)
	}
	return nil
}

func mergeInto(dst, src map[string]string) {
	for key, value := range src {
		dst[key] = value
	}
}

func persistedSessions(messages *hostMessages) ([]state.Session, error) {
	persisted, err := state.ReadState(DefaultStatePath())
	if _, refused := errors.AsType[*state.IncompatibleFormatError](err); refused {
		return nil, err
	}
	if err != nil {
		return nil, wrapHost(messages, err, "session.read", nil)
	}
	return persisted.SnapshotSessions(), nil
}

// ProfileUsers lists the persisted sessions using a profile, following the vendor default when isDefault.
func ProfileUsers(owner *Messages, vendor, name string, isDefault bool) ([]string, error) {
	sessions, err := persistedSessions(owner.owner)
	if err != nil {
		return nil, err
	}
	return profileUsers(sessions, vendor, name, isDefault), nil
}

func profileUsers(sessions []state.Session, vendor, name string, isDefault bool) []string {
	var names []string
	for index := range sessions {
		session := &sessions[index]
		if session.Vendor != vendor {
			continue
		}
		if session.Account == name || (isDefault && session.Account == "") {
			names = append(names, session.Name)
		}
	}
	return names
}

// ResumingSessions lists the sessions of vendor resuming under the vendor default.
func ResumingSessions(owner *Messages, vendor string) ([]string, error) {
	sessions, err := persistedSessions(owner.owner)
	if err != nil {
		return nil, err
	}
	return resumingUnder(sessions, vendor), nil
}

func resumingUnder(sessions []state.Session, vendor string) []string {
	var names []string
	for index := range sessions {
		if sessions[index].Vendor == vendor && sessions[index].Account == "" && sessions[index].ResumeToken != "" {
			names = append(names, sessions[index].Name)
		}
	}
	return names
}

const neubloxKeyName = "neublox"

func spawnEnvVia(messages *hostMessages, entry CatalogEntry, getenv func(string) string, keys *keyproxy.Proxy, owner relayOwner) (map[string]string, func(), error) {
	if entry.Route != contracts.RouteGateway || keys == nil {
		env, err := spawnEnvFor(messages, entry, getenv)
		return env, noRelease, err
	}
	creds, err := loadGatewayCreds(getenv)
	if err != nil {
		return nil, noRelease, wrapHost(messages, err, "gateway.model", map[string]any{modelParam: entry.ID})
	}
	env := gatewayEnvFor(entry.Vendor, creds, entry.Arg)
	if len(env) == 0 {
		return nil, noRelease, &modelNotRedirectableError{Model: entry.ID, Backend: entry.Vendor}
	}
	upstream, err := url.Parse(creds.BaseURL())
	if err != nil {
		return nil, noRelease, wrapHost(messages, err, "gateway.base_url", nil)
	}
	route := keyproxy.GatewayRoute(upstream, gatewayAuthStyle(entry.Vendor), keyproxy.NewSecret(neubloxKeyName, creds.Token()))
	lease, err := relayLease(connectionGatewayPrefix+entry.Vendor, owner)
	if err != nil {
		return nil, noRelease, err
	}
	grant, err := keys.Grant(route, lease)
	if err != nil {
		return nil, noRelease, wrapHost(messages, err, "gateway.key_proxy", nil)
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
