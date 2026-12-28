package host

import (
	"cmp"
	"context"
	"log/slog"
	"path/filepath"
	"time"

	"github.com/Herrscherd/herrscher/core/accounts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/declaration"
	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
	"github.com/Herrscherd/herrscher/core/startupsecret"
	"github.com/Herrscherd/herrscher/core/statedir"
	"github.com/Herrscherd/herrscher/core/usage"
)

// PriceSourceFor returns the price list kept beside statePath.
func PriceSourceFor(statePath string) *usage.PriceSource {
	return &usage.PriceSource{Path: statedir.Prices(statePath), URL: usage.PricesURL, Now: time.Now}
}

// ModelDiscoveryFor returns the model discovery whose cache sits beside statePath and that reads the given price list.
func ModelDiscoveryFor(messages *clitext.Messages, statePath string, prices *usage.PriceSource) *modelcatalog.Discovery {
	dir := filepath.Dir(statePath)
	if envDir := envx.Get("STATE_DIR"); envDir != "" && filepath.Clean(envDir) != filepath.Clean(dir) {
		slog.Warn("HERRSCHER_STATE_DIR differs from --state, the model cache follows --state", "env", envDir, "state", dir)
	}
	return modelcatalog.New(modelcatalog.Needs{
		Messages: messages,
		Dir:      dir,
		Gateway:  startupsecret.GatewayCreds,
		Accounts: func() ([]modelcatalog.Account, error) { return modelAccounts(messages) },
		Prices:   modelPrices{source: prices},
	})
}

// DefaultModelDiscovery returns the model discovery of the default daemon state file.
func DefaultModelDiscovery(messages *clitext.Messages) *modelcatalog.Discovery {
	return modelDiscoveryAt(messages, statedir.DefaultStatePath())
}

// BridgeModelDiscovery returns the model discovery a bridge reads: the one beside statePath, or the default one when the bridge was started without --state.
func BridgeModelDiscovery(messages *clitext.Messages, statePath string) *modelcatalog.Discovery {
	return modelDiscoveryAt(messages, cmp.Or(statePath, statedir.DefaultStatePath()))
}

func modelDiscoveryAt(messages *clitext.Messages, statePath string) *modelcatalog.Discovery {
	return ModelDiscoveryFor(messages, statePath, PriceSourceFor(statePath))
}

func (o Options) withModels(messages *clitext.Messages) Options {
	statePath := cmp.Or(o.StatePath, statedir.DefaultStatePath())
	if o.Prices == nil {
		o.Prices = PriceSourceFor(statePath)
	}
	if o.Models == nil {
		o.Models = ModelDiscoveryFor(messages, statePath, o.Prices)
	}
	return o
}

type modelPrices struct {
	source *usage.PriceSource
}

func (p modelPrices) Load() modelcatalog.PriceOf {
	book := p.source.Load()
	return func(modelID string) (modelcatalog.Price, bool) {
		listed, ok := book.Lookup(modelID)
		return modelcatalog.Price{Rates: ratesPerUnit(listed), Window: listed.Window}, ok
	}
}

func (p modelPrices) Refresh(ctx context.Context) error {
	return p.source.Refresh(ctx)
}

func modelAccounts(messages *clitext.Messages) ([]modelcatalog.Account, error) {
	store, err := accounts.Open(messages, "")
	if err != nil {
		return nil, err
	}
	profiles, err := store.List()
	if err != nil {
		return nil, err
	}
	signedIn := make([]modelcatalog.Account, 0, len(profiles))
	for _, profile := range profiles {
		env, envErr := declaration.ProfileEnv(profile.Vendor, profile.Dir)
		if envErr != nil {
			continue
		}
		signedIn = append(signedIn, modelcatalog.Account{Vendor: profile.Vendor, Env: env, Default: profile.Default})
	}
	return signedIn, nil
}
