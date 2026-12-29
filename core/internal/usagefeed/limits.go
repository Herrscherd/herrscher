package usagefeed

import (
	"context"
	"os"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/accountlist"
	"github.com/Herrscherd/herrscher/core/declaration"
	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
	"github.com/Herrscherd/herrscher/core/usage"
)

// NewLimitsCache returns the cache the limits of the accounts are read through.
func NewLimitsCache() *usage.LimitsCache {
	return &usage.LimitsCache{Now: time.Now, Timeout: usage.LimitsTimeoutFrom(os.Getenv)}
}

// LimitTarget is what reads the limits of account with plugin, in the environment getenv gives.
func LimitTarget(registered plugin.Plugin, account contracts.ProfileName, isDefault bool, getenv func(string) string, models *modelcatalog.Discovery) usage.Target {
	kind := registered.Manifest.Kind
	auth := usage.AuthModeWith(apiKeySet(kind, getenv))
	return usage.Target{
		Vendor:  kind,
		Account: account,
		Default: isDefault,
		Read:    limitReader(registered, getenv, models),
		Access:  contracts.ProbeAccess{Getenv: getenv, Account: account},
		Auth:    auth,
		KeyHint: keyHintOf(kind, getenv),
		Issuer:  issuerOf(kind, auth),
	}
}

func issuerOf(kind string, auth usage.AuthMode) string {
	decl, ok := declaration.Of(kind)
	if !ok {
		return ""
	}
	if auth == usage.AuthKey {
		return decl.Token.Issuer
	}
	return decl.Login.Issuer
}

func apiKeySet(kind string, getenv func(string) string) bool {
	token, declared := declaration.Token(kind)
	return declared && getenv(token.Env) != ""
}

func keyHintOf(kind string, getenv func(string) string) string {
	token, declared := declaration.Token(kind)
	if !declared {
		return ""
	}
	return accountlist.KeyHint(getenv(token.Env))
}

func limitReader(registered plugin.Plugin, getenv func(string) string, models *modelcatalog.Discovery) contracts.LimitReader {
	installed := plugin.Default.Backends()
	return func(ctx context.Context, access contracts.ProbeAccess) (contracts.LimitReport, error) {
		cfg, err := plugin.Resolve(registered.Manifest.Config, getenv)
		if err != nil {
			return contracts.LimitReport{}, err
		}
		access.Config = cfg
		return registered.Limits(ctx, models.ProbeAccess(installed, registered.Manifest.Kind, access))
	}
}

// EnvGetter reads the environment with env over it.
func EnvGetter(env map[string]string) func(string) string {
	return envx.Over(env, os.Getenv)
}
