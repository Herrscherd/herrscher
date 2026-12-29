package modelcatalog

import (
	"context"
	"errors"
	"log/slog"
	"os/exec"
	"path/filepath"
	"slices"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/envx"
)

const (
	discoveryCheckEvery = 10 * time.Minute
	unlistedRetryAfter  = 10 * time.Second
)

// Sources carries the discovered model lists, the hidden model IDs and the price list.
type Sources struct {
	discovered snapshot
	hidden     map[string]bool
	price      PriceOf
	notices    *onceNotices
}

type onceNotices struct {
	mu   sync.Mutex
	seen map[string]bool
}

func newOnceNotices() *onceNotices {
	return &onceNotices{seen: make(map[string]bool)}
}

func (n *onceNotices) first(subject string) bool {
	if n == nil {
		return true
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.seen[subject] {
		return false
	}
	n.seen[subject] = true
	return true
}

// Outcome tells how one vendor answered when it was asked for its models.
type Outcome struct {
	Vendor    string
	Login     string
	Count     int
	Refreshed bool
	Kept      bool
	SignedOut bool
	remarked  bool
	Err       error
}

// Discovery reads and refreshes the model cache beside one daemon state file.
type Discovery struct {
	messages *clitext.Messages
	dir      string
	gateway  func() (contracts.GatewayCreds, error)
	accounts func() ([]Account, error)
	prices   Prices
	notices  *onceNotices
	listing  chan struct{}
	retryAt  time.Time
}

// New builds a model discovery from everything it needs.
func New(needs Needs) *Discovery {
	return &Discovery{
		messages: needs.Messages,
		dir:      needs.Dir,
		gateway:  needs.Gateway,
		accounts: needs.Accounts,
		prices:   needs.Prices,
		notices:  newOnceNotices(),
		listing:  make(chan struct{}, 1),
	}
}

// Sources returns the discovered models of this cache, the hidden IDs and the price list; a nil discovery knows no model.
func (d *Discovery) Sources() Sources {
	if d == nil {
		return Sources{hidden: envx.List(envx.Getenv(envModelsHidden))}
	}
	sources := Sources{hidden: envx.List(envx.Getenv(envModelsHidden)), price: d.prices.Load(), notices: d.notices}
	path := d.cachePath()
	cache, err := loadDiscoveryCache(d.messages, path)
	if err != nil && d.notices.first(path) {
		slog.Warn("model cache unreadable, no model is known until the next refresh", "path", path, "err", err)
	}
	if _, credsErr := d.gateway(); credsErr != nil {
		cache = withoutGatewayRoutes(cache)
	}
	sources.discovered = cache
	return sources
}

// Start refreshes the vendor lists older than the TTL and the price list, now and
// then every ten minutes, so a model released while the daemon runs appears without
// a restart. It does nothing when HERRSCHER_MODELS_DISCOVER is none.
// The returned function stops the loop and waits for it.
func (d *Discovery) Start(ctx context.Context, plugins []plugin.Plugin) func() {
	loopCtx, stop := context.WithCancel(ctx)
	var running sync.WaitGroup
	running.Go(func() { d.keepFresh(loopCtx, plugins) })
	return func() {
		stop()
		running.Wait()
	}
}

func (d *Discovery) keepFresh(ctx context.Context, plugins []plugin.Plugin) {
	if resolveDiscoverySettings().disabled() {
		return
	}
	ticker := time.NewTicker(discoveryCheckEvery)
	defer ticker.Stop()
	for {
		d.refreshLogged(ctx, plugins)
		d.refreshPrices(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (d *Discovery) refreshLogged(ctx context.Context, plugins []plugin.Plugin) {
	outcomes, err := d.refresh(ctx, plugins, false)
	if ctx.Err() != nil {
		return
	}
	if err != nil {
		slog.Warn("model lists not saved", "path", d.cachePath(), "err", err)
	}
	for _, outcome := range outcomes {
		if outcome.Err == nil {
			continue
		}
		level := slog.LevelDebug
		if !outcome.SignedOut && !errors.Is(outcome.Err, exec.ErrNotFound) && d.notices.first(outcome.Vendor+" "+outcome.Err.Error()) {
			level = slog.LevelWarn
		}
		slog.Log(ctx, level, "model discovery failed", "vendor", outcome.Vendor, "kept", outcome.Kept, "err", outcome.Err)
	}
}

func (d *Discovery) refreshPrices(ctx context.Context) {
	err := d.prices.Refresh(ctx)
	if err != nil && ctx.Err() == nil && d.notices.first(err.Error()) {
		slog.Warn("price list not refreshed", "err", err)
	}
}

// EnsureListed asks the backends and waits for their answers when the cache names no model, and does not count a vendor that waits for a login as a failure.
func (d *Discovery) EnsureListed(ctx context.Context, plugins []plugin.Plugin) error {
	if d.listsAny() {
		return nil
	}
	outcomes, err := d.refresh(ctx, plugins, false)
	if err != nil {
		return err
	}
	failures := make([]error, 0, len(outcomes))
	for _, outcome := range outcomes {
		if outcome.Count > 0 {
			return nil
		}
		if !outcome.SignedOut {
			failures = append(failures, outcome.Err)
		}
	}
	return errors.Join(failures...)
}

func (d *Discovery) listsAny() bool {
	cache, err := loadDiscoveryCache(d.messages, d.cachePath())
	return err == nil && cache.listsAny()
}

// EnsureListedFor asks the backends when the cache cannot tell whether one of them serves this model.
func (d *Discovery) EnsureListedFor(ctx context.Context, plugins []plugin.Plugin, modelID string) {
	if d == nil || modelID == "" || !d.mayList(plugins, modelID) {
		return
	}
	select {
	case d.listing <- struct{}{}:
	case <-ctx.Done():
		return
	}
	defer func() { <-d.listing }()
	if time.Now().Before(d.retryAt) || !d.mayList(plugins, modelID) {
		return
	}
	if err := d.askUnlisted(ctx, plugins); err != nil {
		slog.Warn("no model listed yet", "model", modelID, "err", err)
	}
	if ctx.Err() == nil && d.mayList(plugins, modelID) {
		d.retryAt = time.Now().Add(unlistedRetryAfter)
	}
}

func (d *Discovery) mayList(plugins []plugin.Plugin, modelID string) bool {
	cache, err := loadDiscoveryCache(d.messages, d.cachePath())
	if err != nil || !cache.listsAny() {
		return true
	}
	return !cache.names(modelID) && len(signedOutPlugins(cache, plugins, ResolvePolicy(envx.Getenv))) > 0
}

func (d *Discovery) askUnlisted(ctx context.Context, plugins []plugin.Plugin) error {
	cache, err := loadDiscoveryCache(d.messages, d.cachePath())
	if err != nil || !cache.listsAny() {
		return d.EnsureListed(ctx, plugins)
	}
	d.refreshLogged(ctx, signedOutPlugins(cache, plugins, ResolvePolicy(envx.Getenv)))
	return nil
}

func (d *Discovery) refresh(ctx context.Context, plugins []plugin.Plugin, force bool) ([]Outcome, error) {
	path := d.cachePath()
	cache, err := loadDiscoveryCache(d.messages, path)
	if err != nil && d.notices.first(path) {
		slog.Warn("model cache unreadable, asking the backends again", "path", path, "err", err)
	}
	settings := resolveDiscoverySettings()
	settings.logins = d.storedLogins()
	next, outcomes := d.askStale(ctx, plugins, cache, settings, time.Now(), force)
	if !anyToSave(outcomes) {
		return outcomes, nil
	}
	return outcomes, persistRefreshed(ctx, d.messages, path, next, outcomes)
}

func (d *Discovery) storedLogins() vendorLogins {
	accounts, err := d.accounts()
	if err != nil {
		slog.Debug("accounts not read for model discovery", "err", err)
		return nil
	}
	return loginsOf(accounts)
}

// Refresh fetches the price list and asks every backend for its models right away, whatever the age of their last list.
func (d *Discovery) Refresh(ctx context.Context, plugins []plugin.Plugin) ([]Outcome, error) {
	if err := d.prices.Refresh(ctx); err != nil {
		slog.Warn("price list not refreshed", "err", err)
	}
	return d.refresh(ctx, plugins, true)
}

// RefreshVendor asks one vendor for its models right away, whatever the age of its last list, so an account just signed in shows its models without waiting for the daemon.
func (d *Discovery) RefreshVendor(ctx context.Context, plugins []plugin.Plugin, vendor string) ([]Outcome, error) {
	asked := slices.DeleteFunc(slices.Clone(plugins), func(declared plugin.Plugin) bool { return declared.Manifest.Kind != vendor })
	return d.refresh(ctx, asked, true)
}

// ProbeAccess completes what a health probe of one vendor may use: its models and the cheapest one of them.
func (d *Discovery) ProbeAccess(plugins []plugin.Plugin, vendor string, access contracts.ProbeAccess) contracts.ProbeAccess {
	if d == nil {
		return access
	}
	access.Deep = access.Deep && ResolvePolicy(envx.Getenv).Allows(contracts.RouteNative)
	cheapest := 0.0
	entries := Known(plugins, contracts.PolicyAll, d.Sources())
	for idx := range entries {
		entry := &entries[idx]
		if entry.Vendor != vendor || entry.Route != contracts.RouteNative {
			continue
		}
		access.Models = append(access.Models, entry.ModelSpec)
		price := entry.Rates.Input + entry.Rates.Output
		if entry.Hidden || price <= 0 || (access.CheapestModel != "" && price >= cheapest) {
			continue
		}
		access.CheapestModel, cheapest = entry.Arg, price
	}
	return access
}

func (d *Discovery) cachePath() string {
	return filepath.Join(d.dir, CacheName)
}
