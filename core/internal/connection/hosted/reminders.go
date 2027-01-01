package hosted

import (
	"context"
	"errors"
	"log/slog"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/connector"
	"github.com/Herrscherd/herrscher/core/connectors"
)

type noticeBoard struct {
	family   *Family
	gateways Gateways
}

func (b noticeBoard) Post(ctx context.Context, key connectors.ReminderKey, notice connector.OperatorNotice) (connectors.Withdrawal, bool, error) {
	session, reached := b.family.reachedSession()
	if !reached {
		return func(context.Context) bool { return true }, false, nil
	}
	needs := b.family.needs
	text := needs.Texts(needs.Voice.Language(session))(notice.Key, notice.Params)
	return needs.Posts.Remind(ctx, session, key, contracts.Notice{Code: contracts.CodeConnectorNotice, Args: []contracts.Arg{contracts.Text(noticeText, text)}})
}

func (b noticeBoard) Withdrawal(key connectors.ReminderKey) connectors.Withdrawal {
	return b.family.needs.Posts.Withdrawal(key, b.gateways)
}

// Deliver posts what instance asks the operator, or takes it back when notice says so, and reports whether that is settled.
func (f *Family) Deliver(ctx context.Context, gateways Gateways, instance string, notice connector.OperatorNotice) (bool, error) {
	return f.needs.Reminders.Deliver(ctx, noticeBoard{family: f, gateways: gateways}, instance, notice)
}

// RetryWithdrawals tries once more to take back the reminders still visible, and tells the operator which instance has one that stays.
func (f *Family) RetryWithdrawals(ctx context.Context) {
	for _, instance := range f.needs.Reminders.Retry(ctx) {
		f.reminderStuck(instance)
	}
}

func (f *Family) retryEvery(ctx context.Context, period time.Duration) {
	ticker := time.NewTicker(period)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			f.RetryWithdrawals(ctx)
		}
	}
}

func (f *Family) runNotifies(ctx context.Context, log *slog.Logger, gateways Gateways) {
	f.needs.Service.RunNotifies(ctx,
		func(instance string, notice connector.OperatorNotice) bool {
			delivered, err := f.Deliver(ctx, gateways, instance, notice)
			logDelivery(log.With("instance", instance, "key", notice.Key), delivered, err)
			return delivered
		},
		func(instance string, err error) {
			log.Warn("connector notify failed", "instance", instance, "err", err)
		})
}

func logDelivery(log *slog.Logger, delivered bool, err error) {
	quiet := errors.Is(err, ErrQuietHours)
	if err != nil && !quiet {
		log.Warn("connector notice post reported an error", "err", err)
	}
	switch {
	case delivered:
	case quiet:
		log.Debug("connector notice held by the quiet window")
	default:
		log.Warn("connector notice held back, the operator was not reached")
	}
}

func (f *Family) withdrawLeft(ctx context.Context, gateways Gateways) {
	left, err := f.needs.Posts.TakeBackLeft(ctx, gateways, func() { f.raise(contracts.CodeOperatorPostUndrawn) })
	if err != nil {
		f.raise(contracts.CodeOperatorLedgerUnreadable)
	}
	for _, reminder := range left {
		f.needs.Reminders.Retain(reminder.Key, reminder.Withdraw)
	}
}
