package admission

import (
	"fmt"
	"sync"
	"time"
)

// RestartWindow is how long a session waits between two restarts of the daemon.
const RestartWindow = 10 * time.Minute

// RestartLedger keeps when each session last restarted the daemon.
type RestartLedger interface {
	LastSelfRestart(session string) (time.Time, bool)
	RecordSelfRestart(session string, at, forgetBefore time.Time) error
}

// Restarts limits how often a session restarts the daemon. A nil Restarts has no limit.
type Restarts struct {
	mu     sync.Mutex
	ledger RestartLedger
	now    func() time.Time
}

// NewRestarts returns the limit whose restarts are kept in ledger, timed by now.
func NewRestarts(ledger RestartLedger, now func() time.Time) *Restarts {
	return &Restarts{ledger: ledger, now: now}
}

// Admit records a restart by session, or refuses it when the previous one is too recent.
func (r *Restarts) Admit(session string) error {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	now := r.now()
	if previous, ok := r.ledger.LastSelfRestart(session); ok && now.Sub(previous) < RestartWindow {
		return Denied(fmt.Sprintf(
			"herrscher: session %q already restarted the daemon %s ago; a session restarts it once every %s.",
			session, now.Sub(previous).Round(time.Second), RestartWindow,
		))
	}
	return r.ledger.RecordSelfRestart(session, now, now.Add(-RestartWindow))
}
