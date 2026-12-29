package usagefeed

import (
	"log/slog"
	"os"
	"path/filepath"
	"sync"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/accounts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/declaration"
	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
	"github.com/Herrscherd/herrscher/core/usage"
)

type payingAccounts struct {
	store    accounts.Store
	models   *modelcatalog.Discovery
	sessions func() []state.Session
	mu       sync.Mutex
	reported map[string]bool
}

func newPayingAccounts(messages *clitext.Messages, models *modelcatalog.Discovery, sessions func() []state.Session) *payingAccounts {
	store, err := accounts.Open(messages, "")
	if err != nil {
		slog.Warn("usage: account store unavailable", "err", err)
	}
	return &payingAccounts{store: store, models: models, sessions: sessions}
}

func (a *payingAccounts) profiles() []accounts.Profile {
	profiles, err := a.store.List()
	if err != nil {
		slog.Warn("usage: account profiles unreadable", "err", err)
	}
	return profiles
}

func (a *payingAccounts) projectCounts() map[usage.AccountKey][]string {
	return projectCountsByAccount(a.sessions(), a.profiles())
}

func (a *payingAccounts) accountLabels() map[usage.AccountKey]string {
	labels := make(map[usage.AccountKey]string)
	for _, profile := range a.profiles() {
		if profile.Label != "" {
			labels[usage.AccountKey{Vendor: profile.Vendor, Account: profile.Name}] = profile.Label
		}
	}
	return labels
}

func (a *payingAccounts) homes() []usage.TranscriptSource {
	var sources []usage.TranscriptSource
	for _, vendor := range declaration.Kinds(declaration.HasTranscripts) {
		if home := nativeHome(vendor); home != "" {
			sources = append(sources, usage.TranscriptSource{Vendor: vendor, Home: home})
		}
	}
	for _, profile := range a.profiles() {
		sources = append(sources, usage.TranscriptSource{Vendor: profile.Vendor, Account: profile.Name, Home: profile.Dir})
	}
	return sources
}

func nativeHome(vendor string) string {
	name, err := declaration.HomeEnv(vendor)
	if err != nil {
		return ""
	}
	if home := envx.Getenv(name); home != "" {
		return home
	}
	user, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(user, "."+vendor)
}

func (a *payingAccounts) targets() []usage.Target {
	profiles := a.profiles()
	var targets []usage.Target
	installed := plugin.Default.Backends()
	for index := range installed {
		declared := installed[index]
		if declared.Limits == nil {
			continue
		}
		kind := declared.Manifest.Kind
		targets = append(targets, LimitTarget(declared, "", false, EnvGetter(nil), a.models))
		for _, profile := range profiles {
			if profile.Vendor != kind {
				continue
			}
			env, envErr := declaration.ProfileEnv(kind, profile.Dir)
			if envErr != nil {
				a.reportProfileEnv(kind, profile.Name, envErr)
				continue
			}
			targets = append(targets, LimitTarget(declared, contracts.ProfileName(profile.Name), profile.Default, EnvGetter(env), a.models))
		}
	}
	return targets
}

func (a *payingAccounts) reportProfileEnv(vendor, profile string, err error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	key := vendor + ":" + profile
	if a.reported[key] {
		return
	}
	if a.reported == nil {
		a.reported = make(map[string]bool)
	}
	a.reported[key] = true
	slog.Warn("usage: profile env unavailable", "vendor", vendor, "profile", profile, "err", err)
}
