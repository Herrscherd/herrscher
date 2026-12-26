package host

import (
	"fmt"
	"testing"
	"time"
)

const sessionExitHold = 500 * time.Millisecond

func holdSessionExit(t *testing.T, sessions *sessionTable, name string) {
	t.Helper()
	awaitSignal(t, pollEvery(t, time.Millisecond), fmt.Sprintf("session %s registers its driver", name), func() bool {
		return sessions.Lookup(name) != nil
	})
	sessions.mu.Lock()
	time.AfterFunc(sessionExitHold, sessions.mu.Unlock)
}
