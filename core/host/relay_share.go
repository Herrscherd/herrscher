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

func (l *shareLedger) holds(connection, person string) bool {
	if person == "" {
		person = state.LocalPersonID
	}
	if l == nil {
		return person == state.LocalPersonID
	}
	right := l.store.RightOn(connection, person)
	return right.Manages || right.Holds || right.Shared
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
	right := l.store.RightOn(connection, person)
	if right.Manages {
		return contracts.LevelAdmin, nil
	}
	if right.Holds {
		return contracts.LevelSend, nil
	}
	if !right.Shared {
		return "", errConnectionNotShared
	}
	if err := l.store.TouchShare(right.Share.ID, l.now()); err != nil {
		return "", err
	}
	return contracts.Level(right.Share.Level), nil
}
