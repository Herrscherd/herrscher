package host

import (
	"errors"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/bridge"
	"github.com/Herrscherd/herrscher/core/health"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type signInWait struct {
	session string
	vendor  string
	account string
	since   time.Time
}

type signInWaits struct {
	mu    sync.Mutex
	waits map[string]signInWait
}

func (w *signInWaits) clear(session string) {
	if w == nil {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	delete(w.waits, session)
}

func (w *signInWaits) observe(sess state.Session, err error, now time.Time) {
	if w == nil || !refusesSignIn(err) {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.waits == nil {
		w.waits = make(map[string]signInWait)
	}
	w.waits[sess.Name] = signInWait{session: sess.Name, vendor: sess.Vendor, account: sess.Account, since: now}
}

func (w *signInWaits) waiting(vendor string) *health.WaitingSession {
	if w == nil {
		return nil
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	var oldest *signInWait
	for _, wait := range w.waits {
		if wait.vendor != vendor {
			continue
		}
		if oldest == nil || wait.before(*oldest) {
			oldest = &wait
		}
	}
	if oldest == nil {
		return nil
	}
	return &health.WaitingSession{Session: oldest.session, Account: oldest.account}
}

func (w signInWait) before(other signInWait) bool {
	if !w.since.Equal(other.since) {
		return w.since.Before(other.since)
	}
	return w.session < other.session
}

func refusesSignIn(err error) bool {
	failed, ok := errors.AsType[*bridge.TurnFailedError](err)
	return ok && (failed.Notice().Code == contracts.CodeHealthNotLoggedIn || errors.Is(failed, contracts.ErrSignedOut))
}
