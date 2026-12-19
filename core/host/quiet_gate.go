package host

import (
	"slices"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/state"
)

type quietGate struct {
	store *state.State
	now   func() time.Time
}

func (g quietGate) holds(notice contracts.Notice) bool {
	if g.store == nil || blocksQuietWindow(notice.Code) {
		return false
	}
	return g.store.Notifications().Quiet.Contains(g.clock()())
}

func (g quietGate) clock() func() time.Time {
	if g.now == nil {
		return time.Now
	}
	return g.now
}

func blocksQuietWindow(code contracts.Code) bool {
	return slices.Contains(operatorActionCodes(), code)
}

func operatorActionCodes() []contracts.Code {
	return []contracts.Code{contracts.CodeMCPSignInRequired, contracts.CodeConnectorSignIn, contracts.CodeConnectorSignInOAuth, contracts.CodeConnectorReconnect}
}
