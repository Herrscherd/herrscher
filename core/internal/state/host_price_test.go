package state

import (
	"errors"
	"testing"
)

func TestNewPriceKeepsTheExactDecimal(t *testing.T) {
	price, err := NewPrice("0.0104", "EUR")
	if err != nil {
		t.Fatal(err)
	}
	if price.Amount != "0.0104" || price.Currency != "EUR" {
		t.Fatalf("the amount must stay the exact text written, got %+v", price)
	}
}

func TestNewPriceRefusesWhatIsNotAPlainDecimal(t *testing.T) {
	for _, amount := range []string{"", "-1", "1e3", "1,5", "01", ".5", "1."} {
		if _, err := NewPrice(amount, "EUR"); !errors.Is(err, ErrPriceAmount) {
			t.Fatalf("amount %q must be refused, got %v", amount, err)
		}
	}
}

func TestNewPriceRefusesABadCurrency(t *testing.T) {
	for _, currency := range []string{"", "eur", "EU", "EURO", "E1R"} {
		if _, err := NewPrice("1", currency); !errors.Is(err, ErrPriceCurrency) {
			t.Fatalf("currency %q must be refused, got %v", currency, err)
		}
	}
}
