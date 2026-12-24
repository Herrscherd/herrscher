package modelcatalog

import (
	"math"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

const (
	tokensPerPriceUnit = 1_000_000
	priceUnitPrecision = 1_000_000
)

// PricePerUnit is the price of the unit Rates are held in, from the price of one token.
func PricePerUnit(perToken float64) float64 {
	return math.Round(perToken*tokensPerPriceUnit*priceUnitPrecision) / priceUnitPrecision
}

// Tokens are the tokens of one turn, by the price each is paid at.
type Tokens struct {
	UncachedInput int
	Output        int
	CacheRead     int
	CacheWrite    int
}

// Cost is what the tokens cost at these rates. It is zero as soon as one kind of token has
// no price, since a partial estimate must never be shown as a cost.
func (r Rates) Cost(tokens Tokens) float64 {
	priced := [...]struct {
		count int
		price float64
	}{
		{tokens.UncachedInput, r.Input},
		{tokens.Output, r.Output},
		{tokens.CacheRead, r.CacheRead},
		{tokens.CacheWrite, r.CacheWrite},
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

// CostOfTurn is what the event says the turn cost, or an estimate at these rates when the backend reports none.
func (r Rates) CostOfTurn(event contracts.Event) float64 {
	if event.Cost > 0 {
		return event.Cost
	}
	return r.Cost(Tokens{
		UncachedInput: event.TokensIn,
		Output:        event.Tokens,
		CacheRead:     event.CacheRead,
		CacheWrite:    event.CacheCreate,
	})
}
