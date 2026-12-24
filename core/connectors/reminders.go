package connectors

import (
	"context"
	"log/slog"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

const withdrawWarnAfter = 3

// ErrWithdrawPending reports a reminder whose earlier message is still visible, so posting it again would show it twice.
var ErrWithdrawPending = localized.NewSentinel(clitext.HostFaultNoticeWithdrawPending, "the message of an earlier post of this notice is still visible: its withdrawal failed, so the notice is not posted again until the withdrawal succeeds")

// ReminderKey names the notice of an instance the operator is reminded of.
type ReminderKey struct {
	Instance string
	NoticeID string
}

// Withdrawal takes the messages of a reminder back and reports whether none stays visible.
type Withdrawal func(ctx context.Context) bool

// NoticeBoard is where the operator reads the reminders of a family. Post reports whether the operator can read the notice, and returns how to take back whatever part of it was posted. Withdrawal takes back every message posted under a key.
type NoticeBoard interface {
	Post(ctx context.Context, key ReminderKey, notice contracts.OperatorNotice) (Withdrawal, bool, error)
	Withdrawal(key ReminderKey) Withdrawal
}

type pendingWithdrawal struct {
	withdraw Withdrawal
	refusals int
}

// Reminders keeps the reminders of a family that could not be taken back, so that none is posted twice.
type Reminders struct {
	mu    sync.Mutex
	byKey map[ReminderKey]*pendingWithdrawal
}

// NewReminders holds nothing to take back.
func NewReminders() *Reminders {
	return &Reminders{byKey: make(map[ReminderKey]*pendingWithdrawal)}
}

// Deliver posts notice to noticeBoard, or takes back what was posted under its identifier when it asks for that, and reports whether the notice is settled.
func (r *Reminders) Deliver(ctx context.Context, noticeBoard NoticeBoard, instance string, notice contracts.OperatorNotice) (bool, error) {
	key := ReminderKey{Instance: instance, NoticeID: notice.ID}
	if r.Pending(key) {
		return false, ErrWithdrawPending
	}
	if notice.Withdraw {
		return r.settle(ctx, key, noticeBoard.Withdrawal(key)), nil
	}
	withdraw, posted, err := noticeBoard.Post(ctx, key, notice)
	if !posted {
		r.settle(ctx, key, withdraw)
	}
	return posted, err
}

func (r *Reminders) settle(ctx context.Context, key ReminderKey, withdraw Withdrawal) bool {
	if withdraw(ctx) {
		return true
	}
	r.Retain(key, withdraw)
	return false
}

// Pending reports whether a message posted under key still has to be taken back.
func (r *Reminders) Pending(key ReminderKey) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	_, ok := r.byKey[key]
	return ok
}

// Retain keeps a withdrawal that was refused once, for the next retry.
func (r *Reminders) Retain(key ReminderKey, withdraw Withdrawal) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.byKey[key] = &pendingWithdrawal{withdraw: withdraw, refusals: 1}
}

// RetryEvery retries the retained withdrawals each period until ctx ends, and hands stuck the instance of each that has been refused too often.
func (r *Reminders) RetryEvery(ctx context.Context, period time.Duration, stuck func(instance string)) {
	ticker := time.NewTicker(period)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			for _, instance := range r.Retry(ctx) {
				stuck(instance)
			}
		}
	}
}

// Retry retries every retained withdrawal once and returns the instance of each that has now been refused too often.
func (r *Reminders) Retry(ctx context.Context) []string {
	var stuck []string
	for key, entry := range r.entries(func(ReminderKey) bool { return true }) {
		if ctx.Err() != nil {
			break
		}
		cleared, reached := r.attempt(ctx, key, entry)
		if !cleared && ctx.Err() == nil {
			slog.Warn("a message of a reminder is still visible: its withdrawal is retried at the next period", "instance", key.Instance, "notice", key.NoticeID)
		}
		if reached {
			stuck = append(stuck, key.Instance)
		}
	}
	return stuck
}

// Forget retries the withdrawals of a removed instance one last time and reports how many have now been refused too often.
func (r *Reminders) Forget(ctx context.Context, instance string) int {
	stuck := 0
	for key, entry := range r.entries(func(key ReminderKey) bool { return key.Instance == instance }) {
		cleared, reached := r.attempt(ctx, key, entry)
		if !cleared && ctx.Err() == nil {
			slog.Warn("a message of a reminder of a removed instance is still visible: it stays in the ledger for the next start", "instance", instance, "notice", key.NoticeID)
		}
		if reached {
			stuck++
		}
		r.drop(key, entry)
	}
	return stuck
}

func (r *Reminders) entries(match func(ReminderKey) bool) map[ReminderKey]*pendingWithdrawal {
	r.mu.Lock()
	defer r.mu.Unlock()
	picked := make(map[ReminderKey]*pendingWithdrawal)
	for key, entry := range r.byKey {
		if match(key) {
			picked[key] = entry
		}
	}
	return picked
}

func (r *Reminders) attempt(ctx context.Context, key ReminderKey, entry *pendingWithdrawal) (bool, bool) {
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

func (r *Reminders) drop(key ReminderKey, entry *pendingWithdrawal) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.byKey[key] == entry {
		delete(r.byKey, key)
	}
}
