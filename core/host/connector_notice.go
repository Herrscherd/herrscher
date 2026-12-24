package host

import (
	"context"
	"errors"
	"log/slog"
	"sync"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/connectors"
)

const noticeTextParam = "Text"

type connectorNoticeBoard struct {
	notices  *noticeSlot
	sessions []string
	ledger   *operatorPostLedger
	text     func(lang i18n.Language) func(key string, params map[string]any) string
	gateways func() []Deps
}

func (m connectorNoticeBoard) Post(ctx context.Context, key connectors.ReminderKey, notice contracts.OperatorNotice) (connectors.Withdrawal, bool, error) {
	session, reached := operatorSession(m.notices, m.sessions)
	if !reached {
		return func(context.Context) bool { return true }, false, nil
	}
	text := m.text(m.notices.languageOf(session))(notice.Key, notice.Params)
	return m.notices.postToOperator(ctx, session, contracts.Notice{Code: contracts.CodeConnectorNotice, Args: []contracts.Arg{contracts.Text(noticeTextParam, text)}}, m.ledger.visibleOnly(key))
}

func (m connectorNoticeBoard) Withdrawal(key connectors.ReminderKey) connectors.Withdrawal {
	return m.ledger.withdrawNoticeRecords(key, m.gateways)
}

func (v *connectorVerbs) noticeBoard(notices *noticeSlot, sessions []string, gateways func() []Deps) connectorNoticeBoard {
	return connectorNoticeBoard{notices: notices, sessions: sessions, ledger: v.ledger, text: v.pluginText, gateways: gateways}
}

func (v *connectorVerbs) warnStuck(notices *noticeSlot, sessions []string, instance string) {
	notices.hold(contracts.Notice{Code: contracts.CodeConnectorWithdrawStuck, Args: []contracts.Arg{contracts.Text(noticeParamFamily, v.family), contracts.Text(noticeParamInstance, instance)}})
	if session, reached := operatorSession(notices, sessions); reached {
		notices.deliverHeldTo([]string{session})
	}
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
	for _, verbs := range c.families {
		running.Go(func() {
			verbs.service.RunNotifies(ctx,
				func(instance string, notice contracts.OperatorNotice) bool {
					delivered, err := verbs.reminders.Deliver(ctx, verbs.noticeBoard(notices, sessions(), gateways), instance, notice)
					heldByWindow := errors.Is(err, errHeldByQuietWindow)
					if err != nil && !heldByWindow {
						log.Warn("connector notice post reported an error", "family", verbs.family, "instance", instance, "key", notice.Key, "err", err)
					}
					if !delivered {
						reportUnheardConnectorNotice(log, heldByWindow, verbs.family, instance, notice.Key)
					}
					return delivered
				},
				func(instance string, err error) {
					log.Warn("connector notify failed", "family", verbs.family, "instance", instance, "err", err)
				})
		})
		if period := verbs.connector().NotifyEvery(); period > 0 {
			running.Go(func() {
				verbs.reminders.RetryEvery(ctx, period, func(instance string) { verbs.warnStuck(notices, sessions(), instance) })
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
