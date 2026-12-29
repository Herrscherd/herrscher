package modelcatalog

import (
	"bytes"
	"context"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/clitext"
)

type listedPrices map[string]Price

func (l listedPrices) of(modelID string) (Price, bool) {
	price, ok := l[modelID]
	return price, ok
}

type fakePrices struct {
	listed    listedPrices
	refreshed atomic.Int32
}

func (p *fakePrices) Load() PriceOf { return p.listed.of }

func (p *fakePrices) Refresh(context.Context) error {
	p.refreshed.Add(1)
	return errModelsOffline
}

func throughGateway(needs *Needs) {
	needs.Gateway = func() (contracts.GatewayCreds, error) {
		return contracts.NewGatewayCreds("https://gateway.example", "token")
	}
}

func discoveryIn(dir string, change ...func(*Needs)) *Discovery {
	needs := Needs{
		Messages: clitext.NewMessages(),
		Dir:      dir,
		Gateway:  func() (contracts.GatewayCreds, error) { return contracts.GatewayCreds{}, contracts.ErrCredsMissing },
		Accounts: func() ([]Account, error) { return nil, nil },
		Prices:   &fakePrices{},
	}
	for _, apply := range change {
		apply(&needs)
	}
	return New(needs)
}

func servingPlugin(kind string, models ...contracts.ModelSpec) plugin.Plugin {
	return plugin.Plugin{
		Manifest: contracts.Manifest{Kind: kind, Category: contracts.CategoryBackend},
		Discover: liveAnswer(models...),
	}
}

func servedCache(t *testing.T, plugins []plugin.Plugin) snapshot {
	t.Helper()
	cache := emptyDiscoveryCache()
	for idx := range plugins {
		if plugins[idx].Discover == nil {
			continue
		}
		models, err := plugins[idx].Discover(t.Context(), plugin.DiscoveryAccess{})
		if err != nil {
			t.Fatalf("discover %s: %v", plugins[idx].Manifest.Kind, err)
		}
		cache.Vendors[plugins[idx].Manifest.Kind] = vendorDiscovery{FetchedAt: time.Now(), Models: toCached(models)}
	}
	return cache
}

func servedSources(t *testing.T, plugins []plugin.Plugin) Sources {
	t.Helper()
	return Sources{discovered: servedCache(t, plugins)}
}

func listedModels(t *testing.T, plugins []plugin.Plugin, change ...func(*Needs)) *Discovery {
	t.Helper()
	models := discoveryIn(t.TempDir(), change...)
	if err := saveDiscoveryCache(models.messages, models.cachePath(), servedCache(t, plugins)); err != nil {
		t.Fatalf("save the served models: %v", err)
	}
	return models
}

func captureDefaultLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	return &logs
}
