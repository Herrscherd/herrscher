// Package quiet decides whether a notice may reach the operator now or waits for the end of their quiet hours.
package quiet

import (
	"slices"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

// ErrHeld says a notice was not sent because the quiet hours hold it.
var ErrHeld = localized.NewSentinel(clitext.HostHeldByQuietWindow, "the notice was held by the do-not-disturb window")

// Hours is the daily window the operator asked to be left alone in.
type Hours interface {
	Contains(instant time.Time) bool
	UntilEnd(instant time.Time) time.Duration
}

// Needs is what a gate asks of its host: the hours as they are set now, the clock, and a way to run something later.
type Needs struct {
	Hours func() Hours
	Now   func() time.Time
	After func(delay time.Duration, run func())
}

// Gate holds the notices that can wait during the quiet hours; the zero gate has no quiet hours and holds nothing.
type Gate struct {
	needs Needs
}

// New builds the gate of an operator.
func New(needs Needs) Gate {
	return Gate{needs: needs}
}

// Active says whether the quiet hours run now.
func (g Gate) Active() bool {
	return g.needs.Hours != nil && g.needs.Hours().Contains(g.needs.Now())
}

// Holds says whether a notice waits; an agreement to give and an action only the operator can take never wait.
func (g Gate) Holds(notice contracts.Notice, agreement bool) bool {
	if agreement || asksTheOperatorToAct(notice.Code) {
		return false
	}
	return g.Active()
}

// HoldsEvent says whether the notice an event carries waits.
func (g Gate) HoldsEvent(event contracts.Event) bool {
	notice, carried := noticeOf(event.Body)
	return carried && g.Holds(notice, false)
}

func noticeOf(body contracts.EventBody) (contracts.Notice, bool) {
	switch body := body.(type) {
	case contracts.StatusNoticeEvent:
		return body.Notice, true
	case contracts.NoticeEvent:
		return body.Notice, true
	case contracts.ProjectEvent:
		return derefNotice(body.Notice)
	case contracts.CompactionDoneEvent:
		return derefNotice(body.Notice)
	case contracts.CompactionFailedEvent:
		return derefNotice(body.Notice)
	case contracts.CompactResultEvent:
		return derefNotice(body.Notice)
	}
	return contracts.Notice{}, false
}

func derefNotice(notice *contracts.Notice) (contracts.Notice, bool) {
	if notice == nil {
		return contracts.Notice{}, false
	}
	return *notice, true
}

// Arm runs release at the end of the quiet hours.
func (g Gate) Arm(release func()) {
	if g.needs.Hours == nil {
		return
	}
	g.needs.After(g.needs.Hours().UntilEnd(g.needs.Now()), release)
}

func asksTheOperatorToAct(code contracts.Code) bool {
	return slices.Contains(operatorActionCodes(), code)
}

func operatorActionCodes() []contracts.Code {
	return []contracts.Code{contracts.CodeMCPSignInRequired, contracts.CodeConnectorSignIn, contracts.CodeConnectorSignInOAuth, contracts.CodeConnectorSignInLinkStays, contracts.CodeConnectorReconnect}
}
