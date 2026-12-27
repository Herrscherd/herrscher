package usage

import (
	"context"
	"strconv"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/pulse"
)

const quotaWatchEvery = 5 * time.Minute

// QuotaWatch announces the accounts that come close to one of their limits, once per window.
type QuotaWatch struct {
	read     func(context.Context) []AccountLimits
	announce func(contracts.Notice)
	alarm    *QuotaAlarm
}

// NewQuotaWatch returns a watch of the limits read gives.
func NewQuotaWatch(read func(context.Context) []AccountLimits, announce func(contracts.Notice)) *QuotaWatch {
	return &QuotaWatch{read: read, announce: announce, alarm: NewQuotaAlarm()}
}

// Run reads the limits every five minutes until ctx ends.
func (w *QuotaWatch) Run(ctx context.Context) {
	pulse.Every(ctx, quotaWatchEvery, func(ctx context.Context) { w.observe(w.read(ctx)) })
}

func (w *QuotaWatch) observe(readings []AccountLimits) {
	for _, low := range w.alarm.Ring(readings) {
		w.announce(low.notice())
	}
}

func (l LowQuota) notice() contracts.Notice {
	account := l.Account
	if account == "" {
		account = l.Vendor
	}
	return contracts.Notice{Code: contracts.CodeQuotaLow, Args: []contracts.Arg{
		contracts.Text("Backend", l.Vendor),
		contracts.Text("Account", account),
		contracts.Text("Percent", strconv.Itoa(int(l.UsedPercent))),
	}}
}
