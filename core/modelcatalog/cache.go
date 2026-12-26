package modelcatalog

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
	"github.com/Herrscherd/herrscher/internal/atomicfile"
)

// CacheName is the file of the state directory that keeps the discovered models.
const CacheName = "models-discovered.json"

const (
	cacheFileMode      = 0o600
	cacheDirMode       = 0o700
	cacheUpdateTimeout = 10 * time.Second
)

var errCacheLockBusy = localized.NewSentinel(clitext.HostFaultCacheLockBusy, "model cache is held by another writer")

type snapshot struct {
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
	Description   string   `json:"description,omitempty"`
	Role          string   `json:"role,omitempty"`
}

func (c snapshot) listsAny() bool {
	for _, entry := range c.Vendors {
		if len(entry.Models) > 0 {
			return true
		}
	}
	return false
}

func (c snapshot) names(modelID string) bool {
	for _, entry := range c.Vendors {
		if slices.ContainsFunc(entry.Models, func(model cachedModel) bool { return model.ID == modelID }) {
			return true
		}
	}
	return false
}

func withoutGatewayRoutes(cache snapshot) snapshot {
	kept := snapshot{Vendors: make(map[string]vendorDiscovery, len(cache.Vendors))}
	for vendor, entry := range cache.Vendors {
		models := make([]cachedModel, 0, len(entry.Models))
		for idx := range entry.Models {
			if contracts.Route(entry.Models[idx].Route) != contracts.RouteGateway {
				models = append(models, entry.Models[idx])
			}
		}
		entry.Models = models
		kept.Vendors[vendor] = entry
	}
	return kept
}

func loadDiscoveryCache(messages *clitext.Messages, path string) (snapshot, error) {
	data, err := atomicfile.ReadIn(filepath.Dir(path), filepath.Base(path))
	if errors.Is(err, fs.ErrNotExist) {
		return emptyDiscoveryCache(), nil
	}
	if err != nil {
		return emptyDiscoveryCache(), messages.CausedFailure(i18n.English, err, clitext.ModelsCacheRead, nil)
	}
	return decodeDiscoveryCache(messages, data)
}

func emptyDiscoveryCache() snapshot {
	return snapshot{Vendors: make(map[string]vendorDiscovery)}
}

func decodeDiscoveryCache(messages *clitext.Messages, data []byte) (snapshot, error) {
	var cache snapshot
	if err := json.Unmarshal(data, &cache); err != nil {
		return emptyDiscoveryCache(), messages.CausedFailure(i18n.English, err, clitext.ModelsCacheDecode, nil)
	}
	if cache.Vendors == nil {
		cache.Vendors = make(map[string]vendorDiscovery)
	}
	return cache, nil
}

func updateDiscoveryCache(ctx context.Context, messages *clitext.Messages, path string, change func(latest snapshot) snapshot) error {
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

func persistRefreshed(ctx context.Context, messages *clitext.Messages, path string, next snapshot, outcomes []Outcome) error {
	lockCtx, cancel := context.WithTimeout(ctx, cacheUpdateTimeout)
	defer cancel()
	err := updateDiscoveryCache(lockCtx, messages, path, func(latest snapshot) snapshot {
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

func (c snapshot) stale(vendor string, now time.Time, ttl time.Duration) bool {
	entry, ok := c.Vendors[vendor]
	if !ok || len(entry.Models) == 0 || entry.SignedOut {
		return true
	}
	age := now.Sub(entry.FetchedAt)
	return age < 0 || age > ttl
}

func (c snapshot) modelsOf(vendor string) []contracts.ModelSpec {
	entry, ok := c.Vendors[vendor]
	if !ok {
		return nil
	}
	specs := make([]contracts.ModelSpec, 0, len(entry.Models))
	for idx := range entry.Models {
		model := &entry.Models[idx]
		specs = append(specs, contracts.ModelSpec{
			ID: model.ID, Label: model.Label, Arg: model.Arg,
			Efforts: model.Efforts, Route: contracts.Route(model.Route),
			ContextWindow: model.ContextWindow, Hidden: model.Hidden, Default: model.Default,
			Description: model.Description, Role: model.Role,
		})
	}
	return specs
}

func toCached(models []contracts.ModelSpec) []cachedModel {
	cached := make([]cachedModel, 0, len(models))
	for idx := range models {
		model := models[idx]
		cached = append(cached, cachedModel{
			ID: model.ID, Label: model.Label, Arg: model.Arg,
			Efforts: model.Efforts, Route: string(model.Route),
			ContextWindow: model.ContextWindow, Hidden: model.Hidden, Default: model.Default,
			Description: model.Description, Role: model.Role,
		})
	}
	return cached
}

func cloneCache(cache snapshot) snapshot {
	next := snapshot{Vendors: make(map[string]vendorDiscovery, len(cache.Vendors))}
	for vendor, entry := range cache.Vendors {
		next.Vendors[vendor] = entry
	}
	return next
}
