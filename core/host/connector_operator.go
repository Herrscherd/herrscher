package host

import (
	"context"
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/internal/connection/hosted"
	"github.com/Herrscherd/herrscher/core/internal/operatorpost"
	"github.com/Herrscherd/herrscher/core/internal/quiet"
)

type connectorVoice struct {
	notices *noticeSlot
}

func (v connectorVoice) Reaches(session string) bool { return v.notices.reachesOperator(session) }

func (v connectorVoice) Language(session string) i18n.Language { return v.notices.languageOf(session) }

func (v connectorVoice) Tell(ctx context.Context, session string, notice contracts.Notice) {
	v.notices.tellOperator(ctx, session, notice)
}

func (v connectorVoice) Ask(session string, notice contracts.Notice) error {
	if !v.notices.send(session, notice) {
		return errEnvRequestUnheard
	}
	return nil
}

func (v connectorVoice) Raise(sessions func() []string, notice contracts.Notice) {
	v.notices.hold(notice)
	v.notices.deliverHeldTo(sessions())
}

type connectorPosts struct {
	notices *noticeSlot
	ledger  *operatorpost.Ledger
}

func (p connectorPosts) Ready() error { return p.ledger.Verify() }

func (p connectorPosts) Link(ctx context.Context, session string, notice contracts.Notice) (connectors.Withdrawal, error) {
	withdraw, posted, err := p.notices.postToOperator(ctx, session, notice, p.ledger)
	switch {
	case posted:
		return withdraw, nil
	case errors.Is(err, operatorpost.ErrLinkUnconfirmed):
		return withdraw, operatorpost.ErrLinkUnconfirmed
	}
	return withdraw, connectors.ErrSignInNowhere
}

func (p connectorPosts) Remind(ctx context.Context, session string, key connectors.ReminderKey, notice contracts.Notice) (connectors.Withdrawal, bool, error) {
	withdraw, posted, err := p.notices.postToOperator(ctx, session, notice, p.ledger.VisibleOnly(operatorpost.Reminder(key)))
	if errors.Is(err, quiet.ErrHeld) {
		return withdraw, posted, hosted.ErrQuietHours
	}
	return withdraw, posted, err
}

func (p connectorPosts) Withdrawal(key connectors.ReminderKey, gateways hosted.Gateways) connectors.Withdrawal {
	return p.ledger.WithdrawReminder(operatorpost.Reminder(key), gateways)
}

func (p connectorPosts) TakeBackLeft(ctx context.Context, gateways hosted.Gateways, undrawn func()) ([]hosted.LeftReminder, error) {
	records, err := p.ledger.WithdrawLeft(ctx, operatorpost.Restart{Gateways: gateways(), Undrawn: undrawn})
	left := make([]hosted.LeftReminder, 0, len(records))
	for idx := range records {
		key := connectors.ReminderKey{Instance: records[idx].Instance, NoticeID: records[idx].NoticeID}
		left = append(left, hosted.LeftReminder{Key: key, Withdraw: p.ledger.WithdrawRecord(gateways, records[idx])})
	}
	return left, err
}
