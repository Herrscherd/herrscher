package modelcatalog

import (
	"errors"
	"os/exec"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/envx"
)

// PendingLogin is a backend that waits for a login, with the command that signs it in.
type PendingLogin struct {
	Vendor  string `json:"vendor"`
	Command string `json:"command"`
}

// String names the backend and its login command.
func (p PendingLogin) String() string {
	return p.Vendor + " (`" + p.Command + "`)"
}

func joinLogins(logins []PendingLogin) string {
	parts := make([]string, 0, len(logins))
	for _, login := range logins {
		parts = append(parts, login.String())
	}
	return strings.Join(parts, ", ")
}

// PendingLogins lists the backends that serve no model until their login command runs.
func (s Sources) PendingLogins(plugins []plugin.Plugin, policy contracts.RoutePolicy) []PendingLogin {
	signedOut := signedOutPlugins(s.discovered, plugins, policy)
	logins := make([]PendingLogin, 0, len(signedOut))
	for idx := range signedOut {
		if command := loginLine(&signedOut[idx]); command != "" {
			logins = append(logins, PendingLogin{Vendor: signedOut[idx].Manifest.Kind, Command: command})
		}
	}
	return logins
}

func signedOutPlugins(cache snapshot, plugins []plugin.Plugin, policy contracts.RoutePolicy) []plugin.Plugin {
	if !policy.Allows(contracts.RouteNative) {
		return nil
	}
	asked := discoverySettings{vendors: vendorSetting(envx.Getenv(envModelsDiscover))}
	var signedOut []plugin.Plugin
	for idx := range plugins {
		kind := plugins[idx].Manifest.Kind
		if plugins[idx].Discover != nil && asked.enabled(kind) && cache.Vendors[kind].SignedOut {
			signedOut = append(signedOut, plugins[idx])
		}
	}
	return signedOut
}

func loginLine(declared *plugin.Plugin) string {
	if declared.Declaration == nil {
		return ""
	}
	return strings.Join(declared.Declaration.Login.Command, " ")
}

func (e vendorDiscovery) signedOutAfter(err error) bool {
	switch {
	case errors.Is(err, plugin.ErrSignedOut):
		return true
	case errors.Is(err, exec.ErrNotFound):
		return false
	default:
		return e.SignedOut
	}
}

type vendorLogins map[string][]map[string]string

func (l vendorLogins) of(vendor string) []map[string]string {
	if logins, ok := l[vendor]; ok {
		return logins
	}
	return []map[string]string{nil}
}

func loginsOf(accounts []Account) vendorLogins {
	logins := make(vendorLogins)
	for _, account := range accounts {
		known := logins.of(account.Vendor)
		if account.Default {
			logins[account.Vendor] = append([]map[string]string{account.Env}, known...)
			continue
		}
		logins[account.Vendor] = append(known, account.Env)
	}
	return logins
}
