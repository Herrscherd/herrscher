package host

import (
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/localized"
)

var (
	errConnectionNotShared     = localized.NewSentinel(clitext.HostFaultConnectionNotShared, "herrscher: the connection is not shared with this person: its owner shares it with `herrscher connection share`")
	errConnectionRawTokenLevel = localized.NewSentinel(clitext.HostFaultConnectionRawLevel, "herrscher: this connection hands its raw token only to its owner or an admin share: the key proxy does not run, or the backend declares no upstream and gateway it could narrow")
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
	level, share, err := l.currentLevel(connection, person)
	if err != nil || share == "" {
		return level, err
	}
	if touchErr := l.store.TouchShare(share, l.now()); touchErr != nil {
		return 0, touchErr
	}
	return level, nil
}

func (l *shareLedger) currentLevel(connection, person string) (contracts.Level, string, error) {
	if l == nil {
		if person == state.LocalPersonID {
			return contracts.LevelAdmin, "", nil
		}
		return 0, "", errConnectionNotShared
	}
	right := l.store.RightOn(connection, person)
	switch {
	case right.Manages:
		return contracts.LevelAdmin, "", nil
	case right.Holds:
		return contracts.LevelSend, "", nil
	case right.Shared:
		level, err := contracts.ParseLevel(right.Share.Level)
		return level, right.Share.ID, err
	}
	return 0, "", errConnectionNotShared
}

func (l *shareLedger) stillAt(connection, person string, level contracts.Level) bool {
	current, _, err := l.currentLevel(connection, person)
	return err == nil && current == level
}
