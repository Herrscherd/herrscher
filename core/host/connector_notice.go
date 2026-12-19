package host

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

const (
	noticeTextParam   = "Text"
	withdrawWarnAfter = 3
)

var errNoticeWithdrawPending = localized.NewSentinel(clitext.HostFaultNoticeWithdrawPending, "the message of an earlier post of this notice is still visible: its withdrawal failed, so the notice is not posted again until the withdrawal succeeds")

type noticeKey struct {
	instance string
	id       string
}

type pendingWithdrawal struct {
	withdraw func(context.Context) bool
	refusals int
}

type retainedWithdrawals struct {
	mu    sync.Mutex
	byKey map[noticeKey]*pendingWithdrawal
}

func (r *retainedWithdrawals) pending(key noticeKey) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	_, ok := r.byKey[key]
	return ok
}

func (r *retainedWithdrawals) keep(key noticeKey, withdraw func(context.Context) bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.byKey == nil {
		r.byKey = make(map[noticeKey]*pendingWithdrawal)
	}
	r.byKey[key] = &pendingWithdrawal{withdraw: withdraw, refusals: 1}
}

func (r *retainedWithdrawals) retryAll(ctx context.Context) []noticeKey {
	var stuck []noticeKey
	for key, entry := range r.entries(func(noticeKey) bool { return true }) {
		if ctx.Err() != nil {
			break
		}
		cleared, reached := r.attempt(ctx, key, entry)
		if !cleared && ctx.Err() == nil {
			slog.Warn("a message of a reminder is still visible: its withdrawal is retried at the next period", "instance", key.instance, "notice", key.id)
		}
		if reached {
			stuck = append(stuck, key)
		}
	}
	return stuck
}

func (r *retainedWithdrawals) dropInstance(ctx context.Context, instance string) []noticeKey {
	var stuck []noticeKey
	for key, entry := range r.entries(func(key noticeKey) bool { return key.instance == instance }) {
		cleared, reached := r.attempt(ctx, key, entry)
		if !cleared && ctx.Err() == nil {
			slog.Warn("a message of a reminder of a removed instance is still visible: it stays in the ledger for the next start", "instance", instance, "notice", key.id)
		}
		if reached {
			stuck = append(stuck, key)
		}
		r.drop(key, entry)
	}
	return stuck
}

func (r *retainedWithdrawals) entries(match func(noticeKey) bool) map[noticeKey]*pendingWithdrawal {
	r.mu.Lock()
	defer r.mu.Unlock()
	picked := make(map[noticeKey]*pendingWithdrawal)
	for key, entry := range r.byKey {
		if match(key) {
			picked[key] = entry
		}
	}
	return picked
}

func (r *retainedWithdrawals) attempt(ctx context.Context, key noticeKey, entry *pendingWithdrawal) (bool, bool) {
	if entry.withdraw(ctx) {
		r.drop(key, entry)
		return true, false
	}
	if ctx.Err() != nil {
		return false, false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	current, ok := r.byKey[key]
	if !ok {
		return true, false
	}
	if current != entry {
		return false, false
	}
	entry.refusals++
	return false, entry.refusals == withdrawWarnAfter
}

func (r *retainedWithdrawals) drop(key noticeKey, entry *pendingWithdrawal) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.byKey[key] == entry {
		delete(r.byKey, key)
	}
}

func (v *connectorVerbs) retryWithdrawalsEvery(ctx context.Context, period time.Duration, notices *noticeSlot, sessions func() []string) {
	ticker := time.NewTicker(period)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			v.retryWithdrawals(ctx, notices, sessions)
		}
	}
}

func (v *connectorVerbs) retryWithdrawals(ctx context.Context, notices *noticeSlot, sessions func() []string) {
	for _, key := range v.retained.retryAll(ctx) {
		v.warnStuck(notices, sessions(), key)
	}
}

func (v *connectorVerbs) warnStuck(notices *noticeSlot, sessions []string, key noticeKey) {
	notices.hold(contracts.Notice{Code: contracts.CodeConnectorWithdrawStuck, Args: []contracts.Arg{contracts.Text(noticeParamFamily, v.family), contracts.Text(noticeParamInstance, key.instance)}})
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
					delivered, err := verbs.deliverNotice(ctx, notices, instance, sessions(), notice, gateways)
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
			running.Go(func() { verbs.retryWithdrawalsEvery(ctx, period, notices, sessions) })
		}
	}
	running.Wait()
}

func (v *connectorVerbs) deliverNotice(ctx context.Context, notices *noticeSlot, instance string, sessions []string, notice contracts.OperatorNotice, gateways func() []Deps) (bool, error) {
	key := noticeKey{instance: instance, id: notice.ID}
	if v.retained.pending(key) {
		return false, errNoticeWithdrawPending
	}
	if notice.Withdraw {
		return v.withdrawNotice(ctx, key, gateways), nil
	}
	session, reached := operatorSession(notices, sessions)
	if !reached {
		return false, nil
	}
	text := v.pluginText(notices.languageOf(session))(notice.Key, notice.Params)
	withdraw, posted, err := notices.postToOperator(ctx, session, contracts.Notice{Code: contracts.CodeConnectorNotice, Args: []contracts.Arg{contracts.Text(noticeTextParam, text)}}, v.ledger.visibleOnly(key))
	if posted {
		return true, err
	}
	if !withdraw(ctx) {
		v.retained.keep(key, withdraw)
	}
	return false, err
}

func (v *connectorVerbs) withdrawNotice(ctx context.Context, key noticeKey, gateways func() []Deps) bool {
	withdraw := v.ledger.withdrawNoticeRecords(key, gateways)
	if withdraw(ctx) {
		return true
	}
	v.retained.keep(key, withdraw)
	return false
}

func operatorSession(notices *noticeSlot, sessions []string) (string, bool) {
	for _, session := range sessions {
		if notices.reachesOperator(session) {
			return session, true
		}
	}
	return "", false
}
