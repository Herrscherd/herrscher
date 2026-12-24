package host

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/declaration"
	"github.com/Herrscherd/herrscher/core/keyproxy"
	"github.com/Herrscherd/herrscher/core/localized"
	"github.com/Herrscherd/herrscher/core/usage"
	"github.com/Herrscherd/herrscher/core/vault"
)

const (
	tokenVaultKind = "secret"
)

var (
	errTokenExhausted    = localized.NewSentinel(clitext.HostFaultAuthExhausted, "herrscher: the token of this connection has no quota left in its current window: wait for the window to reset or make another connection the default")
	errTokenRefused      = localized.NewSentinel(clitext.HostFaultAuthRefused, "herrscher: the backend refused the token of this connection, which has expired or was revoked: recreate it with the setup command of the backend, then add it again with `herrscher connection add <connection> --token`")
	errConnectionNoToken = localized.NewSentinel(clitext.HostFaultConnectionNoAuth, "herrscher: this connection holds no token in the vault")
)

type connectionTokens struct {
	dir string
}

func defaultConnectionTokens() connectionTokens {
	return connectionTokens{dir: vault.DefaultDir()}
}

func connectionTokenOf(connID string) (contracts.TokenDeclaration, bool) {
	kind, _, _ := strings.Cut(connID, ":")
	return declaration.Token(kind)
}

func tokenPrefixOf(connID string) string {
	decl, _ := connectionTokenOf(connID)
	return decl.VaultPrefix
}

func tokenVaultName(prefix, connID string) string {
	_, name, _ := strings.Cut(connID, ":")
	return prefix + name
}

func (t connectionTokens) present() bool {
	_, err := os.Stat(vault.FilePath(t.dir))
	return !errors.Is(err, os.ErrNotExist)
}

func (t connectionTokens) read(ctx context.Context, name string) (string, error) {
	opened, err := vault.Open(ctx, t.dir)
	if err != nil {
		return "", err
	}
	return opened.Value(name)
}

func (t connectionTokens) load(ctx context.Context, connID string) (string, bool, error) {
	if !t.present() {
		return "", false, nil
	}
	return loadConnectionToken(ctx, t.read, connID)
}

func loadConnectionToken(ctx context.Context, read func(context.Context, string) (string, error), connID string) (string, bool, error) {
	decl, declared := connectionTokenOf(connID)
	if !declared {
		return "", false, nil
	}
	loader := keyproxy.Loader{Vault: read}
	secret, err := loader.Load(ctx, config.KeySource{Name: connID, Vault: tokenVaultName(decl.VaultPrefix, connID)})
	if errors.Is(err, vault.ErrNotFound) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return secret.Value(), true, nil
}

func (t connectionTokens) store(ctx context.Context, connID, token string) error {
	decl, declared := connectionTokenOf(connID)
	if !declared {
		return errConnectionNoToken
	}
	return vault.Edit(ctx, t.dir, true, func(opened *vault.Editor) error {
		return opened.Set(tokenVaultName(decl.VaultPrefix, connID), tokenVaultKind, token)
	})
}

func (t connectionTokens) forget(ctx context.Context, connID string) error {
	decl, declared := connectionTokenOf(connID)
	if !declared || !t.present() {
		return nil
	}
	err := vault.Edit(ctx, t.dir, false, func(opened *vault.Editor) error {
		return opened.Remove(tokenVaultName(decl.VaultPrefix, connID))
	})
	if errors.Is(err, vault.ErrNotFound) {
		return nil
	}
	return err
}

func tokenEnv(decl contracts.TokenDeclaration, token string) map[string]string {
	return map[string]string{decl.Env: token}
}

func holdsStoredToken(ctx context.Context, connID string) bool {
	_, found, err := defaultConnectionTokens().load(ctx, connID)
	return err == nil && found
}

func connectionTokenEnv(ctx context.Context, messages *clitext.Messages, req BackendRequest, vendor string) (map[string]string, func(), bool, error) {
	decl, declared := declaration.Token(vendor)
	if !declared || req.Account != "" || req.Connection == "" {
		return nil, noRelease, false, nil
	}
	lease, err := req.connectionLease(ctx, tokenLeaseLevel(req, vendor))
	if err != nil {
		return nil, noRelease, false, err
	}
	token, found, err := defaultConnectionTokens().load(ctx, req.Connection)
	if err != nil {
		return nil, noRelease, false, messages.CausedFailure(i18n.English, err, clitext.AccountTokenRead, nil)
	}
	if !found {
		if _, declared := connectionTokenOf(req.Connection); declared {
			return nil, noRelease, false, fmt.Errorf("%w: %q", errConnectionNoToken, req.Connection)
		}
		return nil, noRelease, false, nil
	}
	upstream, upstreamDeclared := declaration.UpstreamOf(vendor)
	gateway, routed := declaration.Gateway(vendor)
	if req.Keys == nil || !upstreamDeclared || !routed {
		if lease.Level != contracts.LevelAdmin {
			return nil, noRelease, false, fmt.Errorf("%w: %q", errConnectionRawTokenLevel, req.Connection)
		}
		return tokenEnv(decl, token), noRelease, true, nil
	}
	env, release, err := relayedTokenEnv(messages, req, lease, decl, gateway, upstream, token)
	return env, release, true, err
}

type heldLease struct {
	keyproxy.Lease

	stillHeld func() bool
}

func (req BackendRequest) connectionLease(ctx context.Context, level contracts.Level) (heldLease, error) {
	if req.leases != nil && req.leases.ready {
		return req.leases.lease, req.leases.err
	}
	lease, err := req.resolveLease(ctx, level)
	if req.leases != nil {
		req.leases.ready, req.leases.lease, req.leases.err = true, lease, err
	}
	return lease, err
}

func (req BackendRequest) resolveLease(ctx context.Context, level contracts.Level) (heldLease, error) {
	lease, err := req.shareLease()
	if errors.Is(err, errConnectionNotShared) {
		lease, err = accessLease(ctx, req, level)
	}
	if err != nil {
		return heldLease{}, fmt.Errorf("%w: %q", err, req.Connection)
	}
	return lease, nil
}

func (req BackendRequest) shareLease() (heldLease, error) {
	owner := relayOwner{Session: req.Session, Person: req.Person, Shares: req.Shares}
	lease, err := relayLease(req.Connection, owner)
	if err != nil {
		return heldLease{}, err
	}
	return heldLease{
		Lease:     lease,
		stillHeld: func() bool { return owner.Shares.stillAt(req.Connection, owner.Person, lease.Level) },
	}, nil
}

func relayedTokenEnv(messages *clitext.Messages, req BackendRequest, lease heldLease, decl contracts.TokenDeclaration, gateway contracts.GatewayEnv, upstream contracts.UpstreamDeclaration, token string) (map[string]string, func(), error) {
	target, err := url.Parse(upstream.BaseURL)
	if err != nil {
		return nil, noRelease, messages.CausedFailure(i18n.English, err, clitext.GatewayBaseURL, nil)
	}
	route := keyproxy.SecretRoute(target, keyproxy.AuthBearer, keyproxy.NewSecret(req.Connection, token))
	grant, err := req.Keys.Grant(route, lease.Lease)
	if err != nil {
		return nil, noRelease, messages.CausedFailure(i18n.English, err, clitext.GatewayKeyProxy, nil)
	}
	if !lease.stillHeld() {
		grant.Release()
		return nil, noRelease, errConnectionNotShared
	}
	return map[string]string{decl.Env: grant.Token, gateway.BaseURLEnv: grant.BaseURL + gateway.BaseURLSuffix}, grant.Release, nil
}

func (req BackendRequest) connectionTokenRefusal(ctx context.Context, messages *clitext.Messages, plugin contracts.Plugin) error {
	decl, declared := declaration.Token(plugin.Manifest.Kind)
	if !declared || plugin.Limits == nil || req.Account != "" || req.Connection == "" {
		return nil
	}
	if _, err := req.connectionLease(ctx, tokenLeaseLevel(req, plugin.Manifest.Kind)); err != nil {
		return err
	}
	token, found, err := defaultConnectionTokens().load(ctx, req.Connection)
	if err != nil {
		return messages.CausedFailure(i18n.English, err, clitext.AccountTokenRead, nil)
	}
	if !found {
		return nil
	}
	profile := contracts.ProfileName(tokenVaultName(decl.VaultPrefix, req.Connection))
	target := limitTarget(plugin, profile, false, closedEnvGetter(tokenEnv(decl, token)), req.Models)
	target.Credential = tokenFingerprint(token)
	entry := req.limitsCache().Read(ctx, []usage.Target{target})[0]
	if entry.Refused() {
		return accountTokenRefusal(messages, req.Connection, strings.Join(decl.SetupCommand, " "))
	}
	if entry.Status != usage.LimitsReady || !windowSpent(entry.Limits) {
		return nil
	}
	return clitext.RefuseNamed(messages, errTokenExhausted, clitext.AccountTokenExhausted, contracts.CodeAccountTokenExhausted, req.Connection)
}

func accountTokenRefusal(messages *clitext.Messages, connection, command string) error {
	return clitext.Refuse(messages, clitext.Refusal{
		Key:    clitext.AccountTokenRefused,
		Params: clitext.Params{clitext.ParamName: connection, clitext.ParamCommand: command},
		Notice: contracts.Notice{Code: contracts.CodeAccountTokenRefused, Args: []contracts.Arg{
			contracts.Text(clitext.ParamName, connection),
			contracts.Text(clitext.ParamCommand, command),
		}},
		Cause: errTokenRefused,
	})
}

func tokenFingerprint(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func (req BackendRequest) limitsCache() *usage.LimitsCache {
	if req.Limits != nil {
		return req.Limits
	}
	return newLimitsCache()
}

func windowSpent(limits []contracts.Limit) bool {
	return slices.ContainsFunc(limits, func(limit contracts.Limit) bool {
		return limit.Scope == "" && usage.Remaining(limit) <= 0
	})
}
