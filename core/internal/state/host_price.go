package state

import (
	"errors"
	"regexp"
)

var (
	ErrPriceAmount   = errors.New("hourly price must be a plain decimal such as 0.0104")
	ErrPriceCurrency = errors.New("currency must be an ISO 4217 code such as EUR")
)

var (
	priceAmountPattern   = regexp.MustCompile(`^(0|[1-9][0-9]*)(\.[0-9]+)?$`)
	priceCurrencyPattern = regexp.MustCompile(`^[A-Z]{3}$`)
)

// Price is an hourly cost kept as the exact decimal text the operator wrote.
type Price struct {
	Amount   string `json:"amount"`
	Currency string `json:"currency"`
}

// NewPrice returns the price of a plain decimal amount in an ISO 4217 currency.
func NewPrice(amount, currency string) (*Price, error) {
	if !priceAmountPattern.MatchString(amount) {
		return nil, ErrPriceAmount
	}
	if !priceCurrencyPattern.MatchString(currency) {
		return nil, ErrPriceCurrency
	}
	return &Price{Amount: amount, Currency: currency}, nil
}
