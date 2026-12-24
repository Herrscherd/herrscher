package usage

import (
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func readingAt(status LimitsStatus, percent float64, reset time.Time) []AccountLimits {
	return []AccountLimits{{
		Vendor:  "vendora",
		Account: "main",
		Status:  status,
		Limits:  []contracts.Limit{{Window: contracts.LimitFiveHour, UsedPercent: percent, ResetsAt: reset}},
	}}
}

func TestQuotaAlarmRingsOncePerLimitUntilItResets(t *testing.T) {
	alarm := NewQuotaAlarm()
	reset := fakeAt()
	for _, step := range []struct {
		percent float64
		reset   time.Time
		want    int
	}{
		{percent: 95, reset: reset, want: 1},
		{percent: 97, reset: reset, want: 0},
		{percent: 12, reset: reset.Add(5 * time.Hour), want: 0},
		{percent: 92, reset: reset.Add(5 * time.Hour), want: 1},
	} {
		if low := alarm.Ring(readingAt(LimitsReady, step.percent, step.reset)); len(low) != step.want {
			t.Errorf("Ring at %v percent until %v = %+v, want %d", step.percent, step.reset, low, step.want)
		}
	}
}

func TestQuotaAlarmRingsFromNinetyPercent(t *testing.T) {
	alarm := NewQuotaAlarm()
	if low := alarm.Ring(readingAt(LimitsReady, 89, fakeAt())); len(low) != 0 {
		t.Fatalf("Ring at 89 percent = %+v, want nothing", low)
	}
	low := alarm.Ring(readingAt(LimitsReady, 90, fakeAt()))
	if len(low) != 1 || low[0] != (LowQuota{Vendor: "vendora", Account: "main", UsedPercent: 90}) {
		t.Fatalf("Ring at 90 percent = %+v, want the account and its share used", low)
	}
}

func TestQuotaAlarmIgnoresReadingsThatAreNotReady(t *testing.T) {
	if low := NewQuotaAlarm().Ring(readingAt(LimitsStatus(0), 99, time.Time{})); len(low) != 0 {
		t.Fatalf("Ring for a reading that is not ready = %+v, want nothing", low)
	}
}
