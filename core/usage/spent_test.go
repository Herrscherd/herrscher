package usage

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestAnAccountIsSpentWhenAWindowOfTheWholeAccountIsUsedUp(t *testing.T) {
	cases := map[string]struct {
		reading AccountLimits
		want    bool
	}{
		"used up":           {reading: AccountLimits{Status: LimitsReady, Limits: []contracts.Limit{{UsedPercent: 20}, {UsedPercent: 100}}}, want: true},
		"quota left":        {reading: AccountLimits{Status: LimitsReady, Limits: []contracts.Limit{{UsedPercent: 99}}}},
		"one model used up": {reading: AccountLimits{Status: LimitsReady, Limits: []contracts.Limit{{Scope: "opal", UsedPercent: 100}}}},
		"failed reading":    {reading: AccountLimits{Status: LimitsFailed, Limits: []contracts.Limit{{UsedPercent: 100}}}},
		"no window":         {reading: AccountLimits{Status: LimitsReady}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if got := tc.reading.Spent(); got != tc.want {
				t.Fatalf("Spent() = %v, want %v", got, tc.want)
			}
		})
	}
}
