package host

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/backendkind"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/keyproxy"
	"github.com/Herrscherd/herrscher/core/usage"
	"github.com/Herrscherd/herrscher/core/vault"
)

const (
	claudeOAuthEnv        = "CLAUDE_CODE_OAUTH_TOKEN"
	anthropicAuthEnv      = "ANTHROPIC_AUTH_TOKEN"
	claudeTokenVaultKind  = "secret"
	claudeVaultNamePrefix = "claude-oauth."
)

var errClaudeTokenExhausted = errors.New("herrscher: the Claude token of this connection has no quota left in its current window: wait for the window to reset or make another connection the default")

var errClaudeTokenRefused = errors.New("herrscher: Claude refused the token of this connection, which has expired or was revoked: recreate it with `claude setup-token`, then add it again with `herrscher connection add <connection> --token`")

type claudeTokens struct {
	dir string
}

func defaultClaudeTokens() claudeTokens {
	return claudeTokens{dir: vault.DefaultDir()}
}

func claudeTokenVaultName(connID string) string {
	_, name, _ := strings.Cut(connID, ":")
	return claudeVaultNamePrefix + name
}

func (t claudeTokens) present() bool {
	_, err := os.Stat(vault.FilePath(t.dir))
	return !errors.Is(err, os.ErrNotExist)
}

func (t claudeTokens) read(ctx context.Context, name string) (string, error) {
	opened, err := vault.Open(ctx, t.dir)
	if err != nil {
		return "", err
	}
	return opened.Value(name)
}

func (t claudeTokens) load(ctx context.Context, connID string) (string, bool, error) {
	if !t.present() {
		return "", false, nil
	}
	loader := keyproxy.Loader{Vault: t.read}
	secret, err := loader.Load(ctx, config.KeySource{Name: connID, Vault: claudeTokenVaultName(connID)})
	if errors.Is(err, vault.ErrNotFound) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return secret.Value(), true, nil
}

func (t claudeTokens) store(ctx context.Context, connID, token string) error {
	return vault.Edit(ctx, t.dir, true, func(opened *vault.Vault) error {
		return opened.Set(claudeTokenVaultName(connID), claudeTokenVaultKind, token)
	})
}

func (t claudeTokens) forget(ctx context.Context, connID string) error {
	if !t.present() {
		return nil
	}
	err := vault.Edit(ctx, t.dir, false, func(opened *vault.Vault) error {
		return opened.Remove(claudeTokenVaultName(connID))
	})
	if errors.Is(err, vault.ErrNotFound) {
		return nil
	}
	return err
}

func claudeTokenEnv(token string) map[string]string {
	return map[string]string{claudeOAuthEnv: token}
}

func holdsStoredToken(ctx context.Context, connID string) bool {
	_, found, err := defaultClaudeTokens().load(ctx, connID)
	return err == nil && found
}

func connectionTokenEnv(ctx context.Context, messages *hostMessages, req BackendRequest, vendor string) (map[string]string, bool, error) {
	if vendor != backendkind.Claude || req.Account != "" || req.Connection == "" {
		return nil, false, nil
	}
	token, found, err := defaultClaudeTokens().load(ctx, req.Connection)
	if err != nil {
		return nil, false, wrapHost(messages, err, "account.claude_token", nil)
	}
	if !found {
		return nil, false, nil
	}
	return claudeTokenEnv(token), true, nil
}

func (req BackendRequest) claudeTokenRefusal(ctx context.Context, messages *hostMessages, plugin contracts.Plugin) error {
	if plugin.Manifest.Kind != backendkind.Claude || plugin.Limits == nil || req.Account != "" || req.Connection == "" {
		return nil
	}
	token, found, err := defaultClaudeTokens().load(ctx, req.Connection)
	if err != nil {
		return wrapHost(messages, err, "account.claude_token", nil)
	}
	if !found {
		return nil
	}
	profile := contracts.ProfileName(claudeTokenVaultName(req.Connection))
	target := limitTarget(plugin, profile, false, closedEnvGetter(claudeTokenEnv(token)))
	target.Credential = claudeTokenFingerprint(token)
	entry := req.limitsCache().Read(ctx, []usage.Target{target})[0]
	if entry.Refused() {
		return wrapHost(messages, errClaudeTokenRefused, "account.claude_token_refused", map[string]any{nameParam: req.Connection})
	}
	if entry.Status != usage.LimitsReady || !windowSpent(entry.Limits) {
		return nil
	}
	return wrapHost(messages, errClaudeTokenExhausted, "account.claude_token_exhausted", map[string]any{nameParam: req.Connection})
}

func claudeTokenFingerprint(token string) string {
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
