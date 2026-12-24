// Package modelcatalog lists the models the backends serve and answers which vendor, effort and price go with each of them.
package modelcatalog

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
)

// Rates are the prices of one model, per million tokens.
type Rates struct {
	Input      float64
	Output     float64
	CacheRead  float64
	CacheWrite float64
}

// Price is what the price list says of one model: its rates and its context window.
type Price struct {
	Rates  Rates
	Window int
}

// PriceOf finds a model in the price list.
type PriceOf func(modelID string) (Price, bool)

// Prices is the price list the catalogue reads.
type Prices interface {
	Load() PriceOf
	Refresh(ctx context.Context) error
}

// Account is one signed-in login of a vendor, with the environment that selects it.
type Account struct {
	Vendor  string
	Env     map[string]string
	Default bool
}

// Needs is everything a model discovery works with.
type Needs struct {
	Messages *clitext.Messages
	Dir      string
	Gateway  func() (contracts.GatewayCreds, error)
	Accounts func() ([]Account, error)
	Prices   Prices
}
