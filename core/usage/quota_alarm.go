package usage

import (
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

const quotaLowPercent = 90

// LowQuota is an account close to one of its limits. Account is empty for the vendor's own login.
type LowQuota struct {
	Vendor      string
	Account     string
	UsedPercent float64
}

type quotaKey struct {
	vendor  string
	account string
	window  contracts.LimitWindow
	scope   string
}

// QuotaAlarm tells which limits are running low, each one once until it resets.
type QuotaAlarm struct {
	rungFor map[quotaKey]time.Time
}

// NewQuotaAlarm builds an alarm that has rung for nothing yet.
func NewQuotaAlarm() *QuotaAlarm {
	return &QuotaAlarm{rungFor: make(map[quotaKey]time.Time)}
}

// Ring returns the limits the readings show running low and that it has not told about since they last reset.
func (a *QuotaAlarm) Ring(readings []AccountLimits) []LowQuota {
	var low []LowQuota
	for index := range readings {
		reading := &readings[index]
		if reading.Status != LimitsReady {
			continue
		}
		for _, limit := range reading.Limits {
			if limit.UsedPercent < quotaLowPercent || a.hasRungFor(reading, limit) {
				continue
			}
			low = append(low, LowQuota{Vendor: reading.Vendor, Account: reading.Account, UsedPercent: limit.UsedPercent})
		}
	}
	return low
}

func (a *QuotaAlarm) hasRungFor(reading *AccountLimits, limit contracts.Limit) bool {
	key := quotaKey{vendor: reading.Vendor, account: reading.Account, window: limit.Window, scope: limit.Scope}
	if last, rung := a.rungFor[key]; rung && last.Equal(limit.ResetsAt) {
		return true
	}
	a.rungFor[key] = limit.ResetsAt
	return false
}
