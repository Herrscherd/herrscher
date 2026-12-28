package host

import (
	"fmt"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/turn"
)

func TestOldDriverCannotUnregisterSameNameReplacement(t *testing.T) {
	sessionTab := newSessionTable(clitext.NewMessages(), nil, nil)
	name := "registry-" + turn.NewID()
	oldDriver := testDriver(driverNeeds{name: name})
	replacement := testDriver(driverNeeds{name: name})
	sessionTab.register(oldDriver)
	t.Cleanup(func() { sessionTab.unregister(replacement) })

	sessionTab.register(replacement)
	sessionTab.unregister(oldDriver)

	got := sessionTab.Lookup(name)
	if got != replacement {
		t.Fatalf("old teardown removed replacement driver: got %p want %p", got, replacement)
	}
}

func awaitRegisteredIncarnation(t *testing.T, sessionTab *sessionTable, name, incarnation string) {
	t.Helper()
	awaitSignal(t, pollEvery(t, time.Millisecond), fmt.Sprintf("session %s registers incarnation %s", name, incarnation), func() bool {
		return registeredIncarnation(sessionTab, name) == incarnation
	})
}

func registeredIncarnation(sessionTab *sessionTable, name string) string {
	driver := sessionTab.Lookup(name)
	if driver == nil {
		return ""
	}
	return driver.Signature.Own(contracts.Event{}).SessionIncarnation
}
