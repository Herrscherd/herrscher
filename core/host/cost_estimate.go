package host

import (
	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
	"github.com/Herrscherd/herrscher/core/usage"
)

func ratesPerUnit(perToken usage.Rates) modelcatalog.Rates {
	return modelcatalog.Rates{
		Input:      modelcatalog.PricePerUnit(perToken.In),
		Output:     modelcatalog.PricePerUnit(perToken.Out),
		CacheRead:  modelcatalog.PricePerUnit(perToken.CacheRead),
		CacheWrite: modelcatalog.PricePerUnit(perToken.CacheWrite),
	}
}

func turnCost(event contracts.Event, rates modelcatalog.Rates) float64 {
	if event.Cost > 0 {
		return event.Cost
	}
	return rates.Cost(modelcatalog.Tokens{
		UncachedInput: event.TokensIn,
		Output:        event.Tokens,
		CacheRead:     event.CacheRead,
		CacheWrite:    event.CacheCreate,
	})
}
