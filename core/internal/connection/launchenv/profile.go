package launchenv

import (
	"context"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/declaration"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/keyproxy"
)

const (
	proxyHomeDir = "herrscher-proxy"
	proxyDirMode = 0o700
)

func (e *Environment) accountProfile(ctx context.Context, vendor string) (Access, error) {
	profileDir, env, err := e.profileOf(vendor)
	if err != nil {
		return Access{}, err
	}
	gateway, _ := declaration.Gateway(vendor)
	upstream, configured := e.providerRoute(gateway.Provider)
	if !configured {
		return Access{Env: env}, nil
	}
	grant, err := e.needs.Keys.Grant(upstream, e.lease(connection.ProviderID(gateway.Provider), contracts.LevelWrite))
	if err != nil {
		return Access{}, err
	}
	if preparer, prepared := declaration.Route(vendor); prepared && profileDir != "" {
		proxied, prepareErr := e.prepareProfile(ctx, preparer, gateway, profileDir, grant)
		if prepareErr != nil {
			grant.Release()
			return Access{}, prepareErr
		}
		return Access{Env: proxied, release: grant.Release}, nil
	}
	env[gateway.BaseURLEnv], env[gateway.TokenEnv] = grant.BaseURL+gateway.BaseURLSuffix, grant.Token
	return Access{Env: env, release: grant.Release}, nil
}

func (e *Environment) profileOf(vendor string) (string, map[string]string, error) {
	env := make(map[string]string)
	store, err := e.needs.Profiles()
	if err != nil {
		return "", nil, err
	}
	_, dir, err := store.Resolve(e.launch.Account, vendor)
	if err != nil || dir == "" {
		return "", env, err
	}
	profile, err := declaration.ProfileEnv(vendor, dir)
	if err != nil {
		return "", nil, err
	}
	maps.Copy(env, profile)
	return dir, env, nil
}

func (e *Environment) providerRoute(provider string) (keyproxy.Route, bool) {
	if e.needs.Keys == nil || provider == "" {
		return keyproxy.Route{}, false
	}
	return e.needs.Keys.Provider(provider)
}

func (e *Environment) prepareProfile(ctx context.Context, preparer backend.GatewayPreparer, gateway backend.GatewayEnv, profileDir string, grant keyproxy.Grant) (map[string]string, error) {
	if err := e.makeProxyHome(profileDir); err != nil {
		return nil, err
	}
	sessionDir := filepath.Join(profileDir, proxyHomeDir)
	preparation, err := preparer.PrepareGateway(ctx, backend.GatewayRoute{BaseURL: grant.BaseURL + gateway.BaseURLSuffix, Token: grant.Token, SessionDir: sessionDir})
	if err != nil {
		return nil, e.failure(err, clitext.AccountGatewayPrepare)
	}
	env, err := backend.ApplyGatewayPreparation(sessionDir, preparation, nil)
	if err != nil {
		return nil, e.failure(err, clitext.AccountGatewayApply)
	}
	return env, nil
}

func (e *Environment) makeProxyHome(profileDir string) error {
	root, err := os.OpenRoot(profileDir)
	if err != nil {
		return e.failure(err, clitext.AccountProfileOpen)
	}
	defer obs.CloseRead(root)
	if mkErr := root.Mkdir(proxyHomeDir, proxyDirMode); mkErr != nil && !errors.Is(mkErr, fs.ErrExist) {
		return e.failure(mkErr, clitext.AccountProxyHomeCreate)
	}
	info, err := root.Lstat(proxyHomeDir)
	if err != nil {
		return e.failure(err, clitext.AccountProxyHomeCreate)
	}
	if !info.IsDir() {
		return e.failure(backend.ErrGatewayPreparationPath, clitext.AccountProxyHomeCreate)
	}
	return nil
}

func (e *Environment) failure(cause error, key clitext.Key) error {
	return e.needs.Messages.CausedFailure(i18n.English, cause, key, nil)
}
