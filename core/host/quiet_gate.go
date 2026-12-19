package host

import (
	"slices"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/state"
)

type noticeGate struct {
	store *state.State
	now   func() time.Time
}

func (g noticeGate) holds(notice contracts.Notice, agreement bool) bool {
	if g.store == nil || agreement || blocksQuietWindow(notice.Code) {
		return false
	}
	return g.store.Notifications().Quiet.Contains(g.instant())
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
