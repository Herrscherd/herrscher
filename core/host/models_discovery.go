package host

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/localized"
	"github.com/Herrscherd/herrscher/core/usage"
	"github.com/Herrscherd/herrscher/internal/atomicfile"
)

const (
	envModelsTTL      = "HERRSCHER_MODELS_TTL"
	envModelsTimeout  = "HERRSCHER_MODELS_TIMEOUT"
	envModelsDiscover = "HERRSCHER_MODELS_DISCOVER"
	envModelsHidden   = "HERRSCHER_MODELS_HIDDEN"

	discoveryCacheName   = "models-discovered.json"
	defaultModelsTTL     = time.Hour
	discoveryCheckEvery  = 10 * time.Minute
	defaultModelsTimeout = 15 * time.Second
	discoveryGrace       = 2 * time.Second
	unlistedRetryAfter   = 10 * time.Second
	cacheFileMode        = 0o600
	noneVendors          = "none"
)

const (
	cacheDirMode       = 0o700
	cacheUpdateTimeout = 10 * time.Second
)

var (
	errDiscoveryNoAnswer = localized.NewSentinel(clitext.HostFaultDiscoveryNoAnswer, "no answer before the discovery deadline")
	errCacheLockBusy     = localized.NewSentinel(clitext.HostFaultCacheLockBusy, "model cache is held by another writer")
)

type discoverySettings struct {
	ttl     time.Duration
	timeout time.Duration
	vendors map[string]bool
	policy  contracts.RoutePolicy
	logins  vendorLogins
}

type discoveryCache struct {
	Vendors map[string]vendorDiscovery `json:"vendors"`
}

type vendorDiscovery struct {
	FetchedAt time.Time     `json:"fetchedAt"`
	Models    []cachedModel `json:"models"`
	SignedOut bool          `json:"signedOut,omitempty"`
}

type cachedModel struct {
	ID            string   `json:"id"`
	Label         string   `json:"label"`
	Arg           string   `json:"arg"`
	Efforts       []string `json:"efforts,omitempty"`
	Route         string   `json:"route"`
	ContextWindow int      `json:"contextWindow,omitempty"`
	Hidden        bool     `json:"hidden,omitempty"`
	Default       bool     `json:"default,omitempty"`
}

// Sources carries the discovered model lists, the hidden model IDs and the price list.
type Sources struct {
	discovered discoveryCache
	hidden     map[string]bool
	prices     usage.PriceBook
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

type discoveryOutcome struct {
	Vendor    string
	Login     string
	Count     int
	Refreshed bool
	Kept      bool
	SignedOut bool
	remarked  bool
	Err       error
}

type discoveryJob struct {
	kind   string
	plugin *contracts.Plugin
}

type discoveryAnswer struct {
	models []contracts.ModelSpec
	err    error
}

func (a discoveryAnswer) under(policy contracts.RoutePolicy) discoveryAnswer {
	a.models = contracts.FilterModels(a.models, policy)
	return a
}

// ModelDiscovery reads and refreshes the model cache beside one daemon state file.
type ModelDiscovery struct {
	messages *clitext.Messages
	dir      string
	prices   *usage.PriceSource
	notices  *onceNotices
	listing  chan struct{}
	retryAt  time.Time
}

// Sources returns the discovered models of this cache, the hidden IDs and the price list; a nil discovery knows no model.
func (d *ModelDiscovery) Sources() Sources {
	if d == nil {
		return Sources{hidden: splitSet(envx.Getenv(envModelsHidden))}
	}
	sources := loadSourcesAt(d.messages, d.cachePath(), d.notices)
	sources.prices = d.prices.Load()
	return sources
}

func loadSourcesAt(messages *clitext.Messages, path string, notices *onceNotices) Sources {
	sources := Sources{hidden: splitSet(envx.Getenv(envModelsHidden)), notices: notices}
	cache, err := loadDiscoveryCache(messages, path)
	if err != nil && notices.first(path) {
		slog.Warn("model cache unreadable, no model is known until the next refresh", "path", path, "err", err)
	}
	if _, credsErr := loadGatewayCreds(envx.Getenv); credsErr != nil {
		cache = withoutGatewayRoutes(cache)
	}
	sources.discovered = cache
	return sources
}

func withoutGatewayRoutes(cache discoveryCache) discoveryCache {
	kept := discoveryCache{Vendors: make(map[string]vendorDiscovery, len(cache.Vendors))}
	for vendor, entry := range cache.Vendors {
		models := make([]cachedModel, 0, len(entry.Models))
		for _, model := range entry.Models {
			if contracts.Route(model.Route) != contracts.RouteGateway {
				models = append(models, model)
			}
		}
		entry.Models = models
		kept.Vendors[vendor] = entry
	}
	return kept
}

// Start refreshes the vendor lists older than the TTL and the price list, now and
// then every ten minutes, so a model released while the daemon runs appears without
// a restart. It does nothing when HERRSCHER_MODELS_DISCOVER is none.
// The returned function stops the loop and waits for it.
func (d *ModelDiscovery) Start(ctx context.Context, plugins []contracts.Plugin) func() {
	loopCtx, stop := context.WithCancel(ctx)
	var running sync.WaitGroup
	running.Go(func() { d.keepFresh(loopCtx, plugins) })
	return func() {
		stop()
		running.Wait()
	}
}

func (d *ModelDiscovery) keepFresh(ctx context.Context, plugins []contracts.Plugin) {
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

func (d *ModelDiscovery) refreshLogged(ctx context.Context, plugins []contracts.Plugin) {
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

func (d *ModelDiscovery) refreshPrices(ctx context.Context) {
	err := d.prices.Refresh(ctx)
	if err != nil && ctx.Err() == nil && d.notices.first(err.Error()) {
		slog.Warn("price list not refreshed", "err", err)
	}
}

// EnsureListed asks the backends and waits for their answers when the cache names no model, and does not count a vendor that waits for a login as a failure.
func (d *ModelDiscovery) EnsureListed(ctx context.Context, plugins []contracts.Plugin) error {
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

func (d *ModelDiscovery) listsAny() bool {
	cache, err := loadDiscoveryCache(d.messages, d.cachePath())
	return err == nil && cache.listsAny()
}

func (d *ModelDiscovery) ensureListedFor(ctx context.Context, plugins []contracts.Plugin, modelID string) {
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

func (d *ModelDiscovery) refresh(ctx context.Context, plugins []contracts.Plugin, force bool) ([]discoveryOutcome, error) {
	path := d.cachePath()
	cache, err := loadDiscoveryCache(d.messages, path)
	if err != nil && d.notices.first(path) {
		slog.Warn("model cache unreadable, asking the backends again", "path", path, "err", err)
	}
	settings := resolveDiscoverySettings()
	settings.logins = d.storedLogins()
	next, outcomes := refreshDiscovery(ctx, plugins, cache, settings, time.Now(), force)
	if !anyToSave(outcomes) {
		return outcomes, nil
	}
	return outcomes, persistRefreshed(ctx, d.messages, path, next, outcomes)
}

func (c discoveryCache) listsAny() bool {
	for _, entry := range c.Vendors {
		if len(entry.Models) > 0 {
			return true
		}
	}
	return false
}

func (d *ModelDiscovery) probeAccess(vendor string, access contracts.ProbeAccess) contracts.ProbeAccess {
	if d == nil {
		return access
	}
	access.Deep = access.Deep && ResolvePolicy(envx.Getenv).Allows(contracts.RouteNative)
	cheapest := 0.0
	entries := CatalogAll(contracts.Default.Backends(), contracts.PolicyAll, d.Sources())
	for idx := range entries {
		entry := &entries[idx]
		if entry.Vendor != vendor || entry.Route != contracts.RouteNative {
			continue
		}
		access.Models = append(access.Models, entry.ModelSpec)
		price := entry.rates.input + entry.rates.output
		if entry.Hidden || price <= 0 || (access.CheapestModel != "" && price >= cheapest) {
			continue
		}
		access.CheapestModel, cheapest = entry.Arg, price
	}
	return access
}

func resolveDiscoverySettings() discoverySettings {
	return discoverySettings{
		ttl:     durationSetting(envModelsTTL, defaultModelsTTL),
		timeout: durationSetting(envModelsTimeout, defaultModelsTimeout),
		vendors: vendorSetting(envx.Getenv(envModelsDiscover)),
		policy:  ResolvePolicy(envx.Getenv),
	}
}

func (s discoverySettings) disabled() bool {
	return s.vendors != nil && len(s.vendors) == 0
}

func (s discoverySettings) enabled(vendor string) bool {
	return s.vendors == nil || s.vendors[vendor]
}

func durationSetting(name string, fallback time.Duration) time.Duration {
	text := strings.TrimSpace(envx.Getenv(name))
	if text == "" {
		return fallback
	}
	value, err := time.ParseDuration(text)
	if err != nil || value <= 0 {
		slog.Warn("ignoring invalid model setting", "setting", name, "value", text)
		return fallback
	}
	return value
}

func vendorSetting(raw string) map[string]bool {
	raw = strings.TrimSpace(raw)
	switch raw {
	case "":
		return nil
	case noneVendors:
		return make(map[string]bool)
	default:
		return splitSet(raw)
	}
}

func splitSet(raw string) map[string]bool {
	set := make(map[string]bool)
	for _, item := range strings.Split(raw, ",") {
		if item = strings.TrimSpace(item); item != "" {
			set[item] = true
		}
	}
	return set
}

func discoveryCacheIn(stateDir string) string {
	return filepath.Join(stateDir, discoveryCacheName)
}

// ModelDiscoveryFor returns the model discovery whose cache sits beside statePath.
func ModelDiscoveryFor(owner *clitext.Messages, statePath string) *ModelDiscovery {
	return newModelDiscovery(owner, statePath)
}

func newModelDiscovery(messages *clitext.Messages, statePath string) *ModelDiscovery {
	dir := filepath.Dir(statePath)
	if envDir := envx.Get("STATE_DIR"); envDir != "" && filepath.Clean(envDir) != filepath.Clean(dir) {
		slog.Warn("HERRSCHER_STATE_DIR differs from --state, the model cache follows --state", "env", envDir, "state", dir)
	}
	return &ModelDiscovery{
		messages: messages,
		dir:      dir,
		prices:   &usage.PriceSource{Path: filepath.Join(usageDir(dir), pricesFile), URL: usage.PricesURL, Now: time.Now},
		notices:  newOnceNotices(),
		listing:  make(chan struct{}, 1),
	}
}

// DefaultModelDiscovery returns the model discovery of the default daemon state file.
func DefaultModelDiscovery(owner *clitext.Messages) *ModelDiscovery {
	return ModelDiscoveryFor(owner, DefaultStatePath())
}

// BridgeModelDiscovery returns the model discovery a bridge reads: the one beside statePath, or the default one when the bridge was started without --state.
func BridgeModelDiscovery(owner *clitext.Messages, statePath string) *ModelDiscovery {
	if statePath == "" {
		return DefaultModelDiscovery(owner)
	}
	return ModelDiscoveryFor(owner, statePath)
}

func (o Options) modelDiscovery(messages *clitext.Messages) *ModelDiscovery {
	if o.Models != nil {
		return o.Models
	}
	if o.StatePath == "" {
		return newModelDiscovery(messages, DefaultStatePath())
	}
	return newModelDiscovery(messages, o.StatePath)
}

func (d *ModelDiscovery) cachePath() string {
	return discoveryCacheIn(d.dir)
}

func loadDiscoveryCache(messages *clitext.Messages, path string) (discoveryCache, error) {
	data, err := readFileIn(filepath.Dir(path), filepath.Base(path))
	if errors.Is(err, fs.ErrNotExist) {
		return emptyDiscoveryCache(), nil
	}
	if err != nil {
		return emptyDiscoveryCache(), messages.CausedFailure(i18n.English, err, clitext.ModelsCacheRead, nil)
	}
	return decodeDiscoveryCache(messages, data)
}

func emptyDiscoveryCache() discoveryCache {
	return discoveryCache{Vendors: make(map[string]vendorDiscovery)}
}

func decodeDiscoveryCache(messages *clitext.Messages, data []byte) (discoveryCache, error) {
	var cache discoveryCache
	if err := json.Unmarshal(data, &cache); err != nil {
		return emptyDiscoveryCache(), messages.CausedFailure(i18n.English, err, clitext.ModelsCacheDecode, nil)
	}
	if cache.Vendors == nil {
		cache.Vendors = make(map[string]vendorDiscovery)
	}
	return cache, nil
}

func updateDiscoveryCache(ctx context.Context, messages *clitext.Messages, path string, change func(latest discoveryCache) discoveryCache) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, cacheDirMode); err != nil {
		return messages.CausedFailure(i18n.English, err, clitext.ModelsCacheDir, nil)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return messages.CausedFailure(i18n.English, err, clitext.ModelsCacheDirOpen, nil)
	}
	update := atomicfile.UpdateIn(ctx, root, filepath.Base(path), cacheFileMode, func(current []byte) ([]byte, error) {
		latest := emptyDiscoveryCache()
		if len(current) > 0 {
			decoded, decodeErr := decodeDiscoveryCache(messages, current)
			if decodeErr != nil {
				slog.Warn("model cache unreadable, writing only the refreshed vendors", "path", path, "err", decodeErr)
			}
			latest = decoded
		}
		data, encodeErr := json.MarshalIndent(change(latest), "", "  ")
		if encodeErr != nil {
			return nil, messages.CausedFailure(i18n.English, encodeErr, clitext.ModelsCacheEncode, nil)
		}
		return data, nil
	})
	var replaceErr error
	if update != nil {
		replaceErr = messages.CausedFailure(i18n.English, update, clitext.ModelsCacheReplace, nil)
	}
	return errors.Join(replaceErr, root.Close())
}

func persistRefreshed(ctx context.Context, messages *clitext.Messages, path string, next discoveryCache, outcomes []discoveryOutcome) error {
	lockCtx, cancel := context.WithTimeout(ctx, cacheUpdateTimeout)
	defer cancel()
	err := updateDiscoveryCache(lockCtx, messages, path, func(latest discoveryCache) discoveryCache {
		for _, outcome := range outcomes {
			saved, answered := latest.Vendors[outcome.Vendor], next.Vendors[outcome.Vendor]
			switch {
			case outcome.Refreshed:
				latest.Vendors[outcome.Vendor] = answered
			case outcome.remarked && !saved.FetchedAt.After(answered.FetchedAt):
				saved.SignedOut = answered.SignedOut
				latest.Vendors[outcome.Vendor] = saved
			}
		}
		return latest
	})
	if errors.Is(err, context.DeadlineExceeded) && ctx.Err() == nil {
		return errCacheLockBusy
	}
	return err
}

func (c discoveryCache) stale(vendor string, now time.Time, ttl time.Duration) bool {
	entry, ok := c.Vendors[vendor]
	if !ok || len(entry.Models) == 0 || entry.SignedOut {
		return true
	}
	age := now.Sub(entry.FetchedAt)
	return age < 0 || age > ttl
}

func (c discoveryCache) modelsOf(vendor string) []contracts.ModelSpec {
	entry, ok := c.Vendors[vendor]
	if !ok {
		return nil
	}
	specs := make([]contracts.ModelSpec, 0, len(entry.Models))
	for _, model := range entry.Models {
		specs = append(specs, contracts.ModelSpec{
			ID: model.ID, Label: model.Label, Arg: model.Arg,
			Efforts: model.Efforts, Route: contracts.Route(model.Route),
			ContextWindow: model.ContextWindow, Hidden: model.Hidden, Default: model.Default,
		})
	}
	return specs
}

func refreshDiscovery(ctx context.Context, plugins []contracts.Plugin, cache discoveryCache, settings discoverySettings, now time.Time, force bool) (discoveryCache, []discoveryOutcome) {
	creds, credsErr := loadGatewayCreds(envx.Getenv)
	if credsErr != nil && !errors.Is(credsErr, contracts.ErrCredsMissing) {
		slog.Warn("gateway credentials unusable for model discovery, listing without them", "err", credsErr)
	}
	jobs := discoveryJobs(plugins, cache, settings, now, force, credsErr == nil)
	access := contracts.DiscoveryAccess{Gateway: creds, Policy: settings.policy, Getenv: envx.Getenv}
	answers := askVendors(ctx, jobs, settings, access)
	next := cloneCache(cache)
	outcomes := make([]discoveryOutcome, 0, len(jobs))
	for _, job := range jobs {
		answer, answered := answers[job.kind]
		if !answered {
			answer = discoveryAnswer{err: errDiscoveryNoAnswer}
		}
		outcomes = append(outcomes, applyAnswer(&next, job, answer.under(settings.policy), now))
	}
	sort.Slice(outcomes, func(left, right int) bool { return outcomes[left].Vendor < outcomes[right].Vendor })
	return next, outcomes
}

func discoveryJobs(plugins []contracts.Plugin, cache discoveryCache, settings discoverySettings, now time.Time, force, gatewayReady bool) []discoveryJob {
	if settings.policy == contracts.PolicyGatewayOnly && !gatewayReady {
		return nil
	}
	var jobs []discoveryJob
	for idx := range plugins {
		plugin := &plugins[idx]
		kind := plugin.Manifest.Kind
		if plugin.Discover == nil || !settings.enabled(kind) {
			continue
		}
		if !force && !cache.stale(kind, now, settings.ttl) {
			continue
		}
		jobs = append(jobs, discoveryJob{kind: kind, plugin: plugin})
	}
	return jobs
}

func askVendors(ctx context.Context, jobs []discoveryJob, settings discoverySettings, access contracts.DiscoveryAccess) map[string]discoveryAnswer {
	type reply struct {
		kind   string
		answer discoveryAnswer
	}
	replies := make(chan reply, len(jobs))
	for _, job := range jobs {
		go func(job discoveryJob) {
			vendorCtx, cancel := context.WithTimeout(ctx, settings.timeout)
			defer cancel()
			answer := discoverSignedIn(vendorCtx, job.plugin.Discover, access, settings.logins.of(job.kind))
			replies <- reply{kind: job.kind, answer: answer}
		}(job)
	}
	answers := make(map[string]discoveryAnswer, len(jobs))
	deadline := time.NewTimer(settings.timeout + discoveryGrace)
	defer deadline.Stop()
	for range jobs {
		select {
		case received := <-replies:
			answers[received.kind] = received.answer
		case <-deadline.C:
			return answers
		}
	}
	return answers
}

func applyAnswer(next *discoveryCache, job discoveryJob, answer discoveryAnswer, now time.Time) discoveryOutcome {
	outcome := discoveryOutcome{Vendor: job.kind, Login: loginLine(job.plugin)}
	previous := next.modelsOf(job.kind)
	models, err := answer.models, answer.err
	if err == nil {
		models, err = contracts.PrepareDiscovered(job.kind, models)
	}
	if err != nil {
		outcome.Err, outcome.Kept = err, len(previous) > 0
		outcome.Count = visibleCount(previous)
		entry := next.Vendors[job.kind]
		signedOut := entry.signedOutAfter(err)
		outcome.SignedOut, outcome.remarked = errors.Is(err, contracts.ErrSignedOut), signedOut != entry.SignedOut
		if outcome.remarked {
			entry.SignedOut = signedOut
			next.Vendors[job.kind] = entry
		}
		return outcome
	}
	if len(models) == 0 {
		models = previous
	} else {
		models = append(models, withdrawnModels(previous, models)...)
	}
	next.Vendors[job.kind] = vendorDiscovery{FetchedAt: now, Models: toCached(models)}
	outcome.Count, outcome.Refreshed = visibleCount(models), true
	return outcome
}

func withdrawnModels(previous, served []contracts.ModelSpec) []contracts.ModelSpec {
	listed := make(map[string]bool, len(served))
	for idx := range served {
		listed[served[idx].ID] = true
	}
	var withdrawn []contracts.ModelSpec
	for idx := range previous {
		model := previous[idx]
		if listed[model.ID] {
			continue
		}
		model.Hidden, model.Default = true, false
		withdrawn = append(withdrawn, model)
	}
	return withdrawn
}

func visibleCount(models []contracts.ModelSpec) int {
	count := 0
	for idx := range models {
		if !models[idx].Hidden {
			count++
		}
	}
	return count
}

func toCached(models []contracts.ModelSpec) []cachedModel {
	cached := make([]cachedModel, 0, len(models))
	for idx := range models {
		model := models[idx]
		cached = append(cached, cachedModel{
			ID: model.ID, Label: model.Label, Arg: model.Arg,
			Efforts: model.Efforts, Route: string(model.Route),
			ContextWindow: model.ContextWindow, Hidden: model.Hidden, Default: model.Default,
		})
	}
	return cached
}

func cloneCache(cache discoveryCache) discoveryCache {
	next := discoveryCache{Vendors: make(map[string]vendorDiscovery, len(cache.Vendors))}
	for vendor, entry := range cache.Vendors {
		next.Vendors[vendor] = entry
	}
	return next
}

func anyToSave(outcomes []discoveryOutcome) bool {
	for _, outcome := range outcomes {
		if outcome.Refreshed || outcome.remarked {
			return true
		}
	}
	return false
}
