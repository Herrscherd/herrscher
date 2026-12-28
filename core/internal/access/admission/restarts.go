package admission

import (
	"fmt"
	"sync"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
)

// RestartWindow is how long a session waits between two restarts of the daemon.
const RestartWindow = 10 * time.Minute

// RestartTooSoonError refuses a restart of the daemon to Session, which restarted it Ago before.
type RestartTooSoonError struct {
	Session string
	Ago     time.Duration
}

func (e *RestartTooSoonError) Error() string {
	return fmt.Sprintf("herrscher: session %q already restarted the daemon %s ago; a session restarts it once every %s.", e.Session, e.Ago, RestartWindow)
}

// MessageKey names the sentence of the refusal.
func (e *RestartTooSoonError) MessageKey() clitext.Key {
	return clitext.HostFaultRestartTooSoon
}

// MessageParams returns what the sentence of the refusal names.
func (e *RestartTooSoonError) MessageParams() map[string]any {
	return map[string]any{clitext.ParamSession: e.Session, clitext.ParamElapsed: e.Ago.String(), clitext.ParamWindow: RestartWindow.String()}
}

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
		return DeniedBecause(&RestartTooSoonError{Session: session, Ago: now.Sub(previous).Round(time.Second)})
	}
	return r.ledger.RecordSelfRestart(session, now, now.Add(-RestartWindow))
}
