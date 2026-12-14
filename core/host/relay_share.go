package host

import (
	"errors"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/state"
)

var (
	errConnectionNotShared     = errors.New("herrscher: the connection is not shared with this person: its owner shares it with `herrscher connection share`")
	errConnectionRawTokenLevel = errors.New("herrscher: this connection hands its raw token only to its owner or an admin share: the key proxy does not run, or the backend declares no upstream and gateway it could narrow")
)

type shareLedger struct {
	store    *state.State
	now      func() time.Time
	sessions *sessionTable
}

func newShareLedger(store *state.State) *shareLedger {
	return &shareLedger{store: store, now: time.Now}
}

func (l *shareLedger) withSessions(sessions *sessionTable) *shareLedger {
	l.sessions = sessions
	return l
}

func (l *shareLedger) levelOf(connection, person string) (contracts.Level, error) {
	if person == "" {
		person = state.LocalPersonID
	}
	if l == nil {
		if person == state.LocalPersonID {
			return contracts.LevelAdmin, nil
		}
		return "", errConnectionNotShared
	}
	if l.store.ConnectionManagedBy(connection, person) {
		return contracts.LevelAdmin, nil
	}
	if l.store.ConnectionHeldBy(connection, person) {
		return contracts.LevelSend, nil
	}
	if !l.store.KeepsOrgAccess(connection, person) {
		return "", errConnectionNotShared
	}
	share, found := l.store.ShareOf(connection, person)
	if !found {
		return "", errConnectionNotShared
	}
	if err := l.store.TouchShare(share.ID, l.now()); err != nil {
		return "", err
	}
	return contracts.Level(share.Level), nil
}
