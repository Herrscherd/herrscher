package host

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/eventjournal"
	"github.com/Herrscherd/herrscher/core/internal/session/sessioncmd"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionstore"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

func testLeafNames(t *testing.T) func(string) contracts.Name {
	t.Helper()
	return func(text string) contracts.Name {
		var failures []error
		name := cli.TreeName(text, &failures)
		if len(failures) > 0 {
			t.Fatal(failures[0])
		}
		return name
	}
}

func sessionLeafRegistry(t *testing.T, leaves ...contracts.Command) *cli.Registry {
	t.Helper()
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := mountSessionFamily(reg, leaves...); err != nil {
		t.Fatal(err)
	}
	return reg
}

func watchNeedsOf(st *state.State, journal *eventjournal.Journal) sessioncmd.WatchNeeds {
	return sessioncmd.WatchNeeds{Messages: clitext.NewMessages(), Recorded: recordedIn(st), Events: journal}
}

func mountSessionSettingsForTest(t *testing.T, reg *cli.Registry, st *state.State, living sessioncmd.LifecycleNeeds) {
	t.Helper()
	sessions := idleTable()
	commands, err := sessionSettingsCommands(sessions, fixedLanguage(i18n.English), st, living, nil, newSessionBudget(st, sessions, sessionstore.Spending{Store: st, Tallies: transcripts.NewCache(discardLogger()), Journals: t.TempDir()}, discardLogger()))
	if err != nil {
		t.Fatal(err)
	}
	if err := mountSessionFamily(reg, commands...); err != nil {
		t.Fatal(err)
	}
}

func lifecycleRegistry(t *testing.T, living sessioncmd.LifecycleNeeds) *cli.Registry {
	t.Helper()
	leaves, err := sessioncmd.LifecycleCommands(living)
	if err != nil {
		t.Fatal(err)
	}
	return sessionLeafRegistry(t, leaves...)
}
