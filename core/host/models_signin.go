package host

import (
	"context"
	"errors"
	"log/slog"
	"os/exec"
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/accounts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/declaration"
	"github.com/Herrscherd/herrscher/core/envx"
)

type pendingLogin struct {
	Vendor  string `json:"vendor"`
	Command string `json:"command"`
}

func (p pendingLogin) String() string {
	return p.Vendor + " (`" + p.Command + "`)"
}

func joinLogins(logins []pendingLogin) string {
	parts := make([]string, 0, len(logins))
	for _, login := range logins {
		parts = append(parts, login.String())
	}
	return strings.Join(parts, ", ")
}

func (s Sources) pendingLogins(plugins []contracts.Plugin, policy contracts.RoutePolicy) []pendingLogin {
	signedOut := signedOutPlugins(s.discovered, plugins, policy)
	logins := make([]pendingLogin, 0, len(signedOut))
	for idx := range signedOut {
		if command := loginLine(&signedOut[idx]); command != "" {
			logins = append(logins, pendingLogin{Vendor: signedOut[idx].Manifest.Kind, Command: command})
		}
	}
	return logins
}

func signedOutPlugins(cache discoveryCache, plugins []contracts.Plugin, policy contracts.RoutePolicy) []contracts.Plugin {
	if !policy.Allows(contracts.RouteNative) {
		return nil
	}
	asked := discoverySettings{vendors: vendorSetting(envx.Getenv(envModelsDiscover))}
	var signedOut []contracts.Plugin
	for idx := range plugins {
		kind := plugins[idx].Manifest.Kind
		if plugins[idx].Discover != nil && asked.enabled(kind) && cache.Vendors[kind].SignedOut {
			signedOut = append(signedOut, plugins[idx])
		}
	}
	return signedOut
}

func loginLine(plugin *contracts.Plugin) string {
	if plugin.Declaration == nil {
		return ""
	}
	return strings.Join(plugin.Declaration.Login.Command, " ")
}

func (c discoveryCache) names(modelID string) bool {
	for _, entry := range c.Vendors {
		if slices.ContainsFunc(entry.Models, func(model cachedModel) bool { return model.ID == modelID }) {
			return true
		}
	}
	return false
}

func (e vendorDiscovery) signedOutAfter(err error) bool {
	switch {
	case errors.Is(err, contracts.ErrSignedOut):
		return true
	case errors.Is(err, exec.ErrNotFound):
		return false
	default:
		return e.SignedOut
	}
}

func (d *ModelDiscovery) mayList(plugins []contracts.Plugin, modelID string) bool {
	cache, err := loadDiscoveryCache(d.messages, d.cachePath())
	if err != nil || !cache.listsAny() {
		return true
	}
	return !cache.names(modelID) && len(signedOutPlugins(cache, plugins, ResolvePolicy(envx.Getenv))) > 0
}

func (d *ModelDiscovery) askUnlisted(ctx context.Context, plugins []contracts.Plugin) error {
	cache, err := loadDiscoveryCache(d.messages, d.cachePath())
	if err != nil || !cache.listsAny() {
		return d.EnsureListed(ctx, plugins)
	}
	d.refreshLogged(ctx, signedOutPlugins(cache, plugins, ResolvePolicy(envx.Getenv)))
	return nil
}

type vendorLogins map[string][]map[string]string

func (l vendorLogins) of(vendor string) []map[string]string {
	if logins, ok := l[vendor]; ok {
		return logins
	}
	return []map[string]string{nil}
}

func (d *ModelDiscovery) storedLogins() vendorLogins {
	store, err := accountStore(d.messages, BackendRequest{})
	if err != nil {
		slog.Debug("accounts not read for model discovery", "err", err)
		return nil
	}
	profiles, err := store.List()
	if err != nil {
		slog.Debug("accounts not read for model discovery", "err", err)
		return nil
	}
	return loginsOf(profiles)
}

func loginsOf(profiles []accounts.Profile) vendorLogins {
	logins := make(vendorLogins)
	for _, profile := range profiles {
		env, err := declaration.ProfileEnv(profile.Vendor, profile.Dir)
		if err != nil {
			continue
		}
		known := logins.of(profile.Vendor)
		if profile.Default {
			logins[profile.Vendor] = append([]map[string]string{env}, known...)
			continue
		}
		logins[profile.Vendor] = append(known, env)
	}
	return logins
}

func discoverSignedIn(ctx context.Context, discover contracts.ModelDiscoverer, access contracts.DiscoveryAccess, logins []map[string]string) discoveryAnswer {
	answer := discoveryAnswer{err: contracts.ErrSignedOut}
	for _, env := range logins {
		accountAccess := access
		accountAccess.Getenv = envOver(env, access.Getenv)
		answer.models, answer.err = discover(ctx, accountAccess)
		if !errors.Is(answer.err, contracts.ErrSignedOut) {
			break
		}
	}
	return answer
}

// VendorRefresh is what one vendor answered when it was asked for its models again.
type VendorRefresh struct {
	outcomes []discoveryOutcome
}

// Text says in lang how many models the vendor lists now, or why it lists none, and is empty when the vendor was not asked.
func (r VendorRefresh) Text(messages *clitext.Messages, lang i18n.Language) string {
	if len(r.outcomes) == 0 {
		return ""
	}
	return modelsRefreshText(messages, lang, r.outcomes)
}

// RefreshVendor asks one vendor for its models right away, whatever the age of its last list, so an account just signed in shows its models without waiting for the daemon.
func (d *ModelDiscovery) RefreshVendor(ctx context.Context, plugins []contracts.Plugin, vendor string) (VendorRefresh, error) {
	asked := slices.DeleteFunc(slices.Clone(plugins), func(plugin contracts.Plugin) bool { return plugin.Manifest.Kind != vendor })
	outcomes, err := d.refresh(ctx, asked, true)
	return VendorRefresh{outcomes: outcomes}, err
}
