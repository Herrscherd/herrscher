package host

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/pulse"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/accountlist"
	"github.com/Herrscherd/herrscher/core/accounts"
	"github.com/Herrscherd/herrscher/core/backends"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/declaration"
	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/inflight"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
	"github.com/Herrscherd/herrscher/core/statedir"
	"github.com/Herrscherd/herrscher/core/usage"
)

const (
	transcriptIndexFile = "transcripts.json"
	usageRefreshEvery   = time.Minute
)

func (r *turnRecords) recordUsage(ctx context.Context, sess state.Session, records []usage.Record) {
	r.recordUsageWith(ctx, r.sessions.persists, sess, records)
}

func (r *turnRecords) recordUsageWith(ctx context.Context, persists *inflight.Writes, sess state.Session, records []usage.Record) {
	r.usageLedger().record(ctx, persists, r.languages.session(sess.Name), sess, records)
}

func (r *turnRecords) usageLedger() usageLedger {
	return usageLedger{partDir: r.partDir, current: r.store, messages: r.messages, warnings: r.warnings, log: r.log}
}

type usageLedger struct {
	partDir  string
	current  *state.State
	messages *clitext.Messages
	warnings io.Writer
	log      *slog.Logger
}

func (l usageLedger) record(ctx context.Context, persists *inflight.Writes, lang languageSource, sess state.Session, records []usage.Record) {
	end := persists.Begin()
	defer end()
	ledger := usage.Ledger{Dir: statedir.UsageIn(l.partDir), Now: time.Now, Log: l.log}
	if err := ledger.Append(context.WithoutCancel(ctx), stampUsage(records, l.current, sess, func(connID string) bool { return connection.StoredTokens().Holds(ctx, connID) })); err != nil {
		warnLiveCaused(l.messages, l.warnings, lang, err, clitext.WarnSessionUsage, map[string]any{clitext.ParamName: sess.Name})
	}
}

func (l usageLedger) oneShotRecorder(runtime oneShotSeedRuntime) func(context.Context, state.Session, []usage.Record) {
	return func(ctx context.Context, sess state.Session, records []usage.Record) {
		l.record(ctx, runtime.persists, runtime.languageOf(sess), sess, records)
	}
}

func stampUsage(records []usage.Record, current *state.State, sess state.Session, holdsToken func(connID string) bool) []usage.Record {
	if live, ok := current.FindSession(sess.Name); ok {
		sess = live
	}
	owner := usage.Owner{
		Vendor:       sess.Vendor,
		Account:      sess.Account,
		Host:         sess.Host,
		Person:       sess.Person,
		Connection:   sess.Connection,
		Project:      sess.Project,
		Subscription: current.ConnectionSubscription(sess.Connection),
	}
	owner.NamePayer(holdsToken).Own(records)
	return records
}

func defaultModelVendor(defaultCmd string, models *modelcatalog.Discovery) func() string {
	return func() string {
		modelID := envx.Getenv(modelcatalog.EnvDefaultModel)
		if modelID == "" {
			return ""
		}
		vendor, err := installedBackends(models).Kind(backends.Wish{Model: modelID, Cmd: defaultCmd})
		if err != nil {
			slog.Warn("usage: default model vendor not resolved", "err", err)
			return ""
		}
		return vendor
	}
}

func usageLedgerIn(partDir string, log *slog.Logger) usage.Ledger {
	return usage.Ledger{Dir: statedir.UsageIn(partDir), Now: time.Now, Days: &usage.DayCache{}, Log: log}
}

func usageTranscriptsIn(partDir string, log *slog.Logger) *usage.TranscriptIndex {
	return &usage.TranscriptIndex{Path: filepath.Join(statedir.UsageIn(partDir), transcriptIndexFile), Now: time.Now, Log: log}
}

func startUsageWatch(ctx context.Context, reporter *usage.Reporter) func() {
	watchCtx, stop := context.WithCancel(ctx)
	var running sync.WaitGroup
	running.Go(func() {
		reporter.Refresh(watchCtx)
		pulse.Every(watchCtx, usageRefreshEvery, reporter.Refresh)
	})
	running.Go(func() { reporter.Warm(watchCtx) })
	return func() {
		stop()
		running.Wait()
	}
}

type usageAccounts struct {
	store    accounts.Store
	models   *modelcatalog.Discovery
	sessions func() []state.Session
	mu       sync.Mutex
	reported map[string]bool
}

func newUsageAccounts(messages *clitext.Messages, models *modelcatalog.Discovery, sessions func() []state.Session) *usageAccounts {
	store, err := accounts.Open(messages, "")
	if err != nil {
		slog.Warn("usage: account store unavailable", "err", err)
	}
	return &usageAccounts{store: store, models: models, sessions: sessions}
}

func (a *usageAccounts) profiles() []accounts.Profile {
	profiles, err := a.store.List()
	if err != nil {
		slog.Warn("usage: account profiles unreadable", "err", err)
	}
	return profiles
}

func (a *usageAccounts) projectCounts() map[usage.AccountKey][]string {
	return projectCountsByAccount(a.sessions(), a.profiles())
}

func (a *usageAccounts) accountLabels() map[usage.AccountKey]string {
	labels := make(map[usage.AccountKey]string)
	for _, profile := range a.profiles() {
		if profile.Label != "" {
			labels[usage.AccountKey{Vendor: profile.Vendor, Account: profile.Name}] = profile.Label
		}
	}
	return labels
}

func (a *usageAccounts) homes() []usage.TranscriptSource {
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

func (a *usageAccounts) targets() []usage.Target {
	profiles := a.profiles()
	var targets []usage.Target
	installed := contracts.Default.Backends()
	for index := range installed {
		plugin := installed[index]
		if plugin.Limits == nil {
			continue
		}
		kind := plugin.Manifest.Kind
		targets = append(targets, limitTarget(plugin, "", false, envGetter(nil), a.models))
		for _, profile := range profiles {
			if profile.Vendor != kind {
				continue
			}
			env, envErr := declaration.ProfileEnv(kind, profile.Dir)
			if envErr != nil {
				a.reportProfileEnv(kind, profile.Name, envErr)
				continue
			}
			targets = append(targets, limitTarget(plugin, contracts.ProfileName(profile.Name), profile.Default, envGetter(env), a.models))
		}
	}
	return targets
}

func (a *usageAccounts) reportProfileEnv(vendor, profile string, err error) {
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

func newLimitsCache() *usage.LimitsCache {
	return &usage.LimitsCache{Now: time.Now, Timeout: usage.LimitsTimeoutFrom(os.Getenv)}
}

func limitTarget(plugin contracts.Plugin, account contracts.ProfileName, isDefault bool, getenv func(string) string, models *modelcatalog.Discovery) usage.Target {
	kind := plugin.Manifest.Kind
	auth := usage.AuthModeWith(apiKeySet(kind, getenv))
	return usage.Target{
		Vendor:  kind,
		Account: account,
		Default: isDefault,
		Read:    limitReader(plugin, getenv, models),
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

func limitReader(plugin contracts.Plugin, getenv func(string) string, models *modelcatalog.Discovery) contracts.LimitReader {
	installed := contracts.Default.Backends()
	return func(ctx context.Context, access contracts.ProbeAccess) (contracts.LimitReport, error) {
		cfg, err := contracts.Resolve(plugin.Manifest.Config, getenv)
		if err != nil {
			return contracts.LimitReport{}, err
		}
		access.Config = cfg
		return plugin.Limits(ctx, models.ProbeAccess(installed, plugin.Manifest.Kind, access))
	}
}

func envGetter(env map[string]string) func(string) string {
	return envx.Over(env, os.Getenv)
}
