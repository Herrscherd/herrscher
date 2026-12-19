package host

import (
	"errors"
	"slices"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/state"
)

var errHeldByQuietWindow = errors.New("held by the quiet window")

type noticeGate struct {
	store *state.State
	now   func() time.Time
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
