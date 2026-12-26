package accountlist

import (
	"math"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestTrustedLimitsKeepsOnlyWellFormedRows(t *testing.T) {
	good := LimitRow{Window: contracts.LimitWeekly, Scope: "shared", UsedPercent: 42}
	rows := []LimitRow{
		good,
		{Window: 0, UsedPercent: 1},
		{Window: contracts.LimitFiveHour, Scope: "bad\u0007scope", UsedPercent: 1},
		{Window: contracts.LimitFiveHour, UsedPercent: -1},
		{Window: contracts.LimitFiveHour, UsedPercent: math.NaN()},
		{Window: contracts.LimitFiveHour, UsedPercent: math.Inf(1)},
	}
	kept := Facts{Limits: rows}.trusted().Limits
	if len(kept) != 1 || kept[0].Window != good.Window || kept[0].Scope != good.Scope || kept[0].UsedPercent != good.UsedPercent {
		t.Fatalf("kept = %+v, want only %+v", kept, good)
	}
}

func TestTrustedLimitsReturnsNilWhenNoRowSurvives(t *testing.T) {
	if kept := (Facts{Limits: []LimitRow{{Window: 0}}}).trusted().Limits; kept != nil {
		t.Fatalf("kept = %+v, want nil", kept)
	}
}

func TestTrustedLimitsAreBounded(t *testing.T) {
	rows := make([]LimitRow, maxLimitRows+5)
	for index := range rows {
		rows[index] = LimitRow{Window: contracts.LimitFiveHour, UsedPercent: 1}
	}
	if kept := (Facts{Limits: rows}).trusted().Limits; len(kept) != maxLimitRows {
		t.Fatalf("kept %d rows, want %d", len(kept), maxLimitRows)
	}
}
