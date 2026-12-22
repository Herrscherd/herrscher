package host

import (
	"math"

	"github.com/Herrscherd/herrscher/core/usage"
)

const (
	tokensPerPriceUnit = 1_000_000
	priceUnitPrecision = 1_000_000
)

type modelRates struct {
	input, output, cacheRead, cacheWrite float64
}

func ratesPerUnit(perToken usage.Rates) modelRates {
	return modelRates{
		input:      pricePerUnit(perToken.In),
		output:     pricePerUnit(perToken.Out),
		cacheRead:  pricePerUnit(perToken.CacheRead),
		cacheWrite: pricePerUnit(perToken.CacheWrite),
	}
}

func pricePerUnit(perToken float64) float64 {
	return math.Round(perToken*tokensPerPriceUnit*priceUnitPrecision) / priceUnitPrecision
}

type priceableTokens struct {
	uncachedInput, output, cacheRead, cacheWrite int
}

func estimateTurnCost(reported float64, tokens priceableTokens, rates modelRates) float64 {
	if reported > 0 {
		return reported
	}
	priced := [...]struct {
		count int
		price float64
	}{
		{tokens.uncachedInput, rates.input},
		{tokens.output, rates.output},
		{tokens.cacheRead, rates.cacheRead},
		{tokens.cacheWrite, rates.cacheWrite},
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
