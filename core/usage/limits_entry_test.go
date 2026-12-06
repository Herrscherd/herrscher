package usage

import (
	"errors"
	"fmt"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestLimitsEntryMapsEachReadingToItsStatus(t *testing.T) {
	target := Target{Vendor: "claude", Account: "work"}
	now := time.Unix(0, 0)
	open := []contracts.Limit{{UsedPercent: 20}}
	spent := []contracts.Limit{{UsedPercent: 100}}
	cases := []struct {
		name   string
		limits []contracts.Limit
		err    error
		want   LimitsStatus
	}{
		{"readable with window left", open, nil, LimitsReady},
		{"account window at 0 percent", spent, nil, LimitsExhausted},
		{"limits unavailable", nil, contracts.ErrLimitsUnavailable, LimitsUnavailable},
		{"expired token", nil, ErrAccountExpired, LimitsExpired},
		{"expired token, wrapped", nil, fmt.Errorf("vendor: %w", ErrAccountExpired), LimitsExpired},
		{"other failure", nil, errors.New("boom"), LimitsFailed},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			entry := limitsEntry(target, now, tc.limits, tc.err)
			if entry.Status != tc.want {
				t.Fatalf("status = %v, want %v", entry.Status, tc.want)
			}
		})
	}
}

func TestLimitsEntryDropsTheWindowsOfAnExpiredAccount(t *testing.T) {
	entry := limitsEntry(Target{Vendor: "claude", Account: "work"}, time.Unix(0, 0), []contracts.Limit{{UsedPercent: 20}}, ErrAccountExpired)
	if entry.Status != LimitsExpired || entry.Limits != nil {
		t.Fatalf("entry = %+v, want expired with no window", entry)
	}
}

func TestSpentStatusesRefuseAndOnlyReadableOnesShowLimits(t *testing.T) {
	if !LimitsExpired.spent() || !LimitsExhausted.spent() {
		t.Fatal("expired and exhausted accounts must count as spent")
	}
	if LimitsReady.spent() || LimitsUnavailable.spent() || LimitsFailed.spent() {
		t.Fatal("a readable, unavailable or failed account must not count as spent")
	}
	if !LimitsReady.showsLimits() || !LimitsExhausted.showsLimits() {
		t.Fatal("ready and exhausted accounts show their windows")
	}
	if LimitsExpired.showsLimits() || LimitsUnavailable.showsLimits() || LimitsFailed.showsLimits() {
		t.Fatal("expired, unavailable and failed accounts must not show windows")
	}
}

func TestLimitsStatusNamesAreTheJSONNames(t *testing.T) {
	for status, name := range map[LimitsStatus]string{LimitsReady: "ready", LimitsUnavailable: "unavailable", LimitsFailed: "failed", LimitsExpired: "expired", LimitsExhausted: "exhausted"} {
		text, err := status.MarshalText()
		if err != nil || string(text) != name {
			t.Fatalf("status %v marshals to %q (%v), want %q", status, text, err, name)
		}
		var back LimitsStatus
		if err := back.UnmarshalText([]byte(name)); err != nil || back != status {
			t.Fatalf("%q unmarshals to %v (%v), want %v", name, back, err, status)
		}
	}
}
