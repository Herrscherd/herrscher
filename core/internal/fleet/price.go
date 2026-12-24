package fleet

import (
	"regexp"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

var (
	// ErrPriceAmount names an hourly price that is not a plain decimal.
	ErrPriceAmount = localized.NewSentinel(clitext.HostFaultPriceAmount, "hourly price must be a plain decimal such as 0.0104")
	// ErrPriceCurrency names a currency that is not three uppercase letters.
	ErrPriceCurrency = localized.NewSentinel(clitext.HostFaultPriceCurrency, "currency must be three uppercase letters such as EUR")
)

var (
	priceAmountPattern   = regexp.MustCompile(`^(0|[1-9]\d*)(\.\d+)?$`)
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
