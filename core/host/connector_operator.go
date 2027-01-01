package host

import (
	"context"
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/internal/connection/hosted"
	"github.com/Herrscherd/herrscher/core/internal/operatorpost"
	"github.com/Herrscherd/herrscher/core/internal/quiet"
)

type connectorPosts struct {
	line   operatorLine
	ledger *operatorpost.Ledger
	cut    func(kind string) bool
}

func (p connectorPosts) Ready() error { return p.ledger.Verify() }

func (p connectorPosts) Link(ctx context.Context, session string, notice contracts.Notice) (connectors.Withdrawal, error) {
	withdraw, posted, err := p.line.Post(ctx, session, notice, p.ledger)
	switch {
	case posted:
		return withdraw, nil
	case errors.Is(err, operatorpost.ErrLinkUnconfirmed):
		return withdraw, operatorpost.ErrLinkUnconfirmed
	}
	return withdraw, connectors.ErrSignInNowhere
}

func (p connectorPosts) Remind(ctx context.Context, session string, key connectors.ReminderKey, notice contracts.Notice) (connectors.Withdrawal, bool, error) {
	withdraw, posted, err := p.line.Post(ctx, session, notice, p.ledger.VisibleOnly(operatorpost.Reminder(key)))
	if errors.Is(err, quiet.ErrHeld) {
		return withdraw, posted, hosted.ErrQuietHours
	}
	return withdraw, posted, err
}

func (p connectorPosts) Withdrawal(key connectors.ReminderKey, gateways hosted.Gateways) connectors.Withdrawal {
	return p.ledger.WithdrawReminder(operatorpost.Reminder(key), gateways)
}

func (p connectorPosts) TakeBackLeft(ctx context.Context, gateways hosted.Gateways, undrawn func()) ([]hosted.LeftReminder, error) {
	records, err := p.ledger.WithdrawLeft(ctx, operatorpost.Restart{Gateways: gateways(), Undrawn: undrawn, Cut: p.cut})
	left := make([]hosted.LeftReminder, 0, len(records))
	for idx := range records {
		key := connectors.ReminderKey{Instance: records[idx].Instance, NoticeID: records[idx].NoticeID}
		left = append(left, hosted.LeftReminder{Key: key, Withdraw: p.ledger.WithdrawRecord(gateways, records[idx])})
	}
	return left, err
}
