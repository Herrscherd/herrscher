package host

import (
	"context"
	"errors"
	"log/slog"
	"sync"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

const (
	noticeConnectorNotice = "selftools.connector_notice"
	noticeTextParam       = "Text"
)

var errNoticeWithdrawPending = errors.New("the message of an earlier post of this notice is still visible: its withdrawal failed, so the notice is not posted again until the withdrawal succeeds")

type noticeKey struct {
	instance string
	id       string
}

type retainedWithdrawals struct {
	mu    sync.Mutex
	byKey map[noticeKey]func(context.Context) bool
}

func (r *retainedWithdrawals) get(key noticeKey) (func(context.Context) bool, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	withdraw, ok := r.byKey[key]
	return withdraw, ok
}

func (r *retainedWithdrawals) keep(key noticeKey, withdraw func(context.Context) bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.byKey == nil {
		r.byKey = make(map[noticeKey]func(context.Context) bool)
	}
	r.byKey[key] = withdraw
}

func (r *retainedWithdrawals) release(key noticeKey) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.byKey, key)
}

func (r *retainedWithdrawals) dropInstance(ctx context.Context, instance string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for key, withdraw := range r.byKey {
		if key.instance != instance {
			continue
		}
		if !withdraw(ctx) {
			slog.Warn("a message of a reminder of a removed instance is still visible: it stays in the ledger for the next start", "instance", instance, "notice", key.id)
		}
		delete(r.byKey, key)
	}
}

func (c *connectorHost) runNotifies(ctx context.Context, log *slog.Logger, notices *noticeSlot, sessions func() []string) {
	if c == nil {
		return
	}
	var running sync.WaitGroup
	for _, verbs := range c.families {
		running.Go(func() {
			verbs.service.RunNotifies(ctx,
				func(instance string, notice contracts.OperatorNotice) bool {
					delivered, err := verbs.deliverNotice(ctx, notices, instance, sessions(), notice)
					if err != nil {
						log.Warn("connector notice post reported an error", "family", verbs.family, "instance", instance, "key", notice.Key, "err", err)
					}
					if !delivered {
						log.Warn("connector notice held back, the operator was not reached", "family", verbs.family, "instance", instance, "key", notice.Key)
					}
					return delivered
				},
				func(instance string, err error) {
					log.Warn("connector notify failed", "family", verbs.family, "instance", instance, "err", err)
				})
		})
	}
	running.Wait()
}

func (v *connectorVerbs) deliverNotice(ctx context.Context, notices *noticeSlot, instance string, sessions []string, notice contracts.OperatorNotice) (bool, error) {
	key := noticeKey{instance: instance, id: notice.ID}
	if withdraw, retained := v.retained.get(key); retained {
		if !withdraw(ctx) {
			return false, errNoticeWithdrawPending
		}
		v.retained.release(key)
	}
	session, reached := operatorSession(notices, sessions)
	if !reached {
		return false, nil
	}
	text := v.pluginText(notices.languageOf(session))(notice.Key, notice.Params)
	withdraw, posted, err := notices.postToOperator(ctx, session, noticeConnectorNotice, map[string]any{noticeTextParam: text}, v.ledger.visibleOnly())
	if posted {
		return true, err
	}
	if !withdraw(ctx) {
		v.retained.keep(key, withdraw)
	}
	return false, err
}

func operatorSession(notices *noticeSlot, sessions []string) (string, bool) {
	for _, session := range sessions {
		if notices.reachesOperator(session) {
			return session, true
		}
	}
	return "", false
}
