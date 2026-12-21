package host

import (
	"slices"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type heldByQuietWindowError struct{}

func (heldByQuietWindowError) Error() string {
	return string(clitext.HostHeldByQuietWindow)
}

var errHeldByQuietWindow error = heldByQuietWindowError{}

const (
	minutesPerHour = 60
	minutesPerDay  = 24 * minutesPerHour
)

type noticeGate struct {
	store *state.State
	now   func() time.Time
	after func(time.Duration, func())
}

func (g noticeGate) untilEnd() time.Duration {
	instant := g.instant()
	minute := instant.Hour()*minutesPerHour + instant.Minute()
	remaining := (int(g.store.Notifications().Quiet.To) - minute + minutesPerDay) % minutesPerDay
	if remaining == 0 {
		remaining = minutesPerDay
	}
	return time.Duration(remaining)*time.Minute - time.Duration(instant.Second())*time.Second - time.Duration(instant.Nanosecond())
}

func (g noticeGate) arm(release func()) {
	if g.after != nil {
		g.after(g.untilEnd(), release)
		return
	}
	time.AfterFunc(g.untilEnd(), release)
}

func (g noticeGate) holds(notice contracts.Notice, agreement bool) bool {
	if agreement || blocksQuietWindow(notice.Code) {
		return false
	}
	return g.active()
}

func (g noticeGate) holdsEvent(event contracts.Event) bool {
	return event.Notice != nil && g.holds(*event.Notice, false)
}

func (g noticeGate) active() bool {
	return g.store != nil && g.store.Notifications().Quiet.Contains(g.instant())
}

func (g noticeGate) instant() time.Time {
	if g.now == nil {
		return time.Now()
	}
	return g.now()
}

func blocksQuietWindow(code contracts.Code) bool {
	return slices.Contains(operatorActionCodes(), code)
}

func operatorActionCodes() []contracts.Code {
	return []contracts.Code{contracts.CodeMCPSignInRequired, contracts.CodeConnectorSignIn, contracts.CodeConnectorSignInOAuth, contracts.CodeConnectorSignInLinkStays, contracts.CodeConnectorReconnect}
}
