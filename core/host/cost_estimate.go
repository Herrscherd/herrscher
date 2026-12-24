package host

import (
	"math"

	"github.com/Herrscherd/herrscher/core/modelcatalog"
	"github.com/Herrscherd/herrscher/core/usage"
)

const (
	tokensPerPriceUnit = 1_000_000
	priceUnitPrecision = 1_000_000
)

func ratesPerUnit(perToken usage.Rates) modelcatalog.Rates {
	return modelcatalog.Rates{
		Input:      pricePerUnit(perToken.In),
		Output:     pricePerUnit(perToken.Out),
		CacheRead:  pricePerUnit(perToken.CacheRead),
		CacheWrite: pricePerUnit(perToken.CacheWrite),
	}
}

func pricePerUnit(perToken float64) float64 {
	return math.Round(perToken*tokensPerPriceUnit*priceUnitPrecision) / priceUnitPrecision
}

type priceableTokens struct {
	uncachedInput, output, cacheRead, cacheWrite int
}

func estimateTurnCost(reported float64, tokens priceableTokens, rates modelcatalog.Rates) float64 {
	if reported > 0 {
		return reported
	}
	priced := [...]struct {
		count int
		price float64
	}{
		{tokens.uncachedInput, rates.Input},
		{tokens.output, rates.Output},
		{tokens.cacheRead, rates.CacheRead},
		{tokens.cacheWrite, rates.CacheWrite},
	}
	total := 0.0
	for _, category := range priced {
		if category.count <= 0 {
			continue
		}
		if category.price <= 0 {
			return 0
		}
		total += float64(category.count) * category.price
	}
	return total / tokensPerPriceUnit
}
