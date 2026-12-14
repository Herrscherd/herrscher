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
	person = state.PersonOrLocal(person)
	if l == nil {
		return person == state.LocalPersonID
	}
	right := l.store.RightOn(connection, person)
	return right.Manages || right.Holds || right.Shared
}

func (l *shareLedger) levelOf(connection, person string) (contracts.Level, error) {
	level, share, err := l.currentLevel(connection, person)
	if err != nil || share == "" {
		return level, err
	}
	if touchErr := l.store.TouchShare(share, l.now()); touchErr != nil {
		return "", touchErr
	}
	return level, nil
}

func (l *shareLedger) currentLevel(connection, person string) (contracts.Level, string, error) {
	person = state.PersonOrLocal(person)
	if l == nil {
		if person == state.LocalPersonID {
			return contracts.LevelAdmin, "", nil
		}
		return "", "", errConnectionNotShared
	}
	right := l.store.RightOn(connection, person)
	switch {
	case right.Manages:
		return contracts.LevelAdmin, "", nil
	case right.Holds:
		return contracts.LevelSend, "", nil
	case right.Shared:
		return contracts.Level(right.Share.Level), right.Share.ID, nil
	}
	return "", "", errConnectionNotShared
}

func (l *shareLedger) stillAt(connection, person string, level contracts.Level) bool {
	current, _, err := l.currentLevel(connection, person)
	return err == nil && current == level
}
