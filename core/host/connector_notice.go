package host

import (
	"context"
	"errors"
	"log/slog"
	"sync"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/internal/operatorpost"
	"github.com/Herrscherd/herrscher/core/internal/quiet"
)

const noticeTextParam = "Text"

type connectorNoticeBoard struct {
	notices  *noticeSlot
	sessions []string
	ledger   *operatorpost.Ledger
	text     func(lang i18n.Language) func(key string, params map[string]any) string
	gateways func() []Deps
}

func (m connectorNoticeBoard) Post(ctx context.Context, key connectors.ReminderKey, notice contracts.OperatorNotice) (connectors.Withdrawal, bool, error) {
	session, reached := operatorSession(m.notices, m.sessions)
	if !reached {
		return func(context.Context) bool { return true }, false, nil
	}
	text := m.text(m.notices.languageOf(session))(notice.Key, notice.Params)
	return m.notices.postToOperator(ctx, session, contracts.Notice{Code: contracts.CodeConnectorNotice, Args: []contracts.Arg{contracts.Text(noticeTextParam, text)}}, m.ledger.VisibleOnly(operatorpost.Reminder(key)))
}

func (m connectorNoticeBoard) Withdrawal(key connectors.ReminderKey) connectors.Withdrawal {
	return m.ledger.WithdrawReminder(operatorpost.Reminder(key), currentGateways(m.gateways))
}

func (f *connectorFamily) noticeBoard(notices *noticeSlot, sessions []string, gateways func() []Deps) connectorNoticeBoard {
	return connectorNoticeBoard{notices: notices, sessions: sessions, ledger: f.operator.ledger, text: f.operator.messages.External, gateways: gateways}
}

func reportUnheardConnectorNotice(log *slog.Logger, heldByWindow bool, family, instance, key string) {
	if heldByWindow {
		log.Debug("connector notice held by the quiet window", "family", family, "instance", instance, "key", key)
		return
	}
	log.Warn("connector notice held back, the operator was not reached", "family", family, "instance", instance, "key", key)
}

func (c *connectorHost) runNotifies(ctx context.Context, log *slog.Logger, notices *noticeSlot, sessions func() []string, gateways func() []Deps) {
	if c == nil {
		return
	}
	var running sync.WaitGroup
	for _, family := range c.families {
		running.Go(func() {
			family.service.RunNotifies(ctx,
				func(instance string, notice contracts.OperatorNotice) bool {
					delivered, err := family.reminders.Deliver(ctx, family.noticeBoard(notices, sessions(), gateways), instance, notice)
					heldByWindow := errors.Is(err, quiet.ErrHeld)
					if err != nil && !heldByWindow {
						log.Warn("connector notice post reported an error", "family", family.name, "instance", instance, "key", notice.Key, "err", err)
					}
					if !delivered {
						reportUnheardConnectorNotice(log, heldByWindow, family.name, instance, notice.Key)
					}
					return delivered
				},
				func(instance string, err error) {
					log.Warn("connector notify failed", "family", family.name, "instance", instance, "err", err)
				})
		})
		if period := family.service.Connector().NotifyEvery(); period > 0 {
			running.Go(func() {
				family.reminders.RetryEvery(ctx, period, func(instance string) { family.operator.reminderStuck(sessions(), instance) })
			})
		}
	}
	running.Wait()
}

func operatorSession(notices *noticeSlot, sessions []string) (string, bool) {
	for _, session := range sessions {
		if notices.reachesOperator(session) {
			return session, true
		}
	}
	return "", false
}
