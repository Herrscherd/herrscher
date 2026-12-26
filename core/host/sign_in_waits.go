package host

import (
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/health"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type signInWaits struct {
	mu     sync.Mutex
	failed map[string]time.Time
}

func (w *signInWaits) clear(session string) {
	if w == nil {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	delete(w.failed, session)
}

func (w *signInWaits) fail(session string, failedAt time.Time) {
	if w == nil {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.failed == nil {
		w.failed = make(map[string]time.Time)
	}
	w.failed[session] = failedAt
}

func (w *signInWaits) waiting(sessions []state.Session, vendor string, account contracts.ProfileName, isDefault bool) *health.WaitingSession {
	if w == nil {
		return nil
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	var oldest *state.Session
	var since time.Time
	for index := range sessions {
		sess := &sessions[index]
		failedAt, failed := w.failed[sess.Name]
		if !failed || !waitsOn(sess, vendor, account, isDefault) {
			continue
		}
		if oldest == nil || failedAt.Before(since) || (failedAt.Equal(since) && sess.Name < oldest.Name) {
			oldest, since = sess, failedAt
		}
	}
	if oldest == nil {
		return nil
	}
	return &health.WaitingSession{Session: oldest.Name, Account: oldest.Account}
}

func waitsOn(sess *state.Session, vendor string, account contracts.ProfileName, isDefault bool) bool {
	if sess.Vendor != vendor || sess.Archived || !usesLocalAccounts(sess) {
		return false
	}
	return sess.Account == string(account) || (isDefault && sess.Account == "")
}
