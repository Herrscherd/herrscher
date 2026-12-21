package approval

import (
	"errors"
	"testing"
)

func TestRiskMarshalTextWritesOnlyARating(t *testing.T) {
	for _, risk := range Risks() {
		text, err := risk.MarshalText()
		if err != nil || string(text) != risk.String() {
			t.Fatalf("MarshalText(%s) = %q, %v, want the rating word", risk, text, err)
		}
	}
	for _, value := range []Risk{0, RiskHigh + 1} {
		if _, err := value.MarshalText(); !errors.Is(err, errUnknownRisk) {
			t.Fatalf("MarshalText(%d) err = %v, want errUnknownRisk", value, err)
		}
	}
}
