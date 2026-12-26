package host

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/sessioncmd"
	"github.com/Herrscherd/herrscher/core/internal/state"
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

func runSessionLeaf(t *testing.T, reg *cli.Registry, verb string, input contracts.Input) {
	t.Helper()
	if _, err := reg.Run(principalCtx(t, authz.LocalPrincipal), []string{nsSession, verb}, input); err != nil {
		t.Fatalf("session %s: %v", verb, err)
	}
}

func mountSessionSettingsForTest(t *testing.T, reg *cli.Registry, st *state.State, living sessioncmd.LifecycleNeeds) {
	t.Helper()
	sessions := newSessionTable(clitext.NewMessages(), nil, nil)
	commands, err := sessionSettingsCommands(sessions, fixedLanguage(i18n.English), st, living, nil, newSessionBudget(st, sessions, transcriptLedger{store: st, folds: transcripts.NewCache(discardLogger()), partDir: t.TempDir()}, discardLogger()))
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
