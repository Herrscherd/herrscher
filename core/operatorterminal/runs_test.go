package operatorterminal

import (
	"errors"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/terminalcmd"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/accounts/accountcmd"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/commandregistry"
)

func refusedRuns(t *testing.T) terminalcmd.Runs {
	t.Helper()
	reg := commandregistry.New(clitext.NewMessages())
	if err := terminalcmd.Mount(reg, nil); err != nil {
		t.Fatal(err)
	}
	runs := make(terminalcmd.Runs)
	leaves := reg.Index().Leaves()
	for index := range leaves {
		runs[terminalcmd.Key(leaves[index].Path...)] = terminalcmd.Refuse(leaves[index].Path)
	}
	return runs
}

func terminalRegistryError(runs terminalcmd.Runs) error {
	_, err := NewRegistry(clitext.NewMessages(), runs, i18n.English)
	return err
}

func TestTheTerminalRegistryAcceptsARunForEveryLeaf(t *testing.T) {
	if err := terminalRegistryError(refusedRuns(t)); err != nil {
		t.Fatal(err)
	}
}

func TestTheTerminalRegistryReportsALeafWithoutRun(t *testing.T) {
	runs := refusedRuns(t)
	delete(runs, terminalcmd.Key("proxy", "events"))
	err := terminalRegistryError(runs)
	if err == nil || !strings.Contains(err.Error(), "terminal command without run: proxy events") {
		t.Fatalf("error %v, want the proxy events command reported without run", err)
	}
}

func TestTheTerminalRegistryReportsARunWithoutLeaf(t *testing.T) {
	runs := refusedRuns(t)
	runs[terminalcmd.Key("account", "purge")] = terminalcmd.Refuse([]string{"account", "purge"})
	err := terminalRegistryError(runs)
	if err == nil || !strings.Contains(err.Error(), "run without terminal command: account purge") {
		t.Fatalf("error %v, want the account purge run reported without command", err)
	}
}

func TestTheTerminalRegistryReportsANilRun(t *testing.T) {
	runs := refusedRuns(t)
	runs[terminalcmd.Key(terminalcmd.FamilyAccount, terminalcmd.VerbList)] = nil
	if err := terminalRegistryError(runs); err == nil {
		t.Fatal("nil run accepted")
	}
}

func TestTheDaemonRefusesATerminalCommandItHasNoRunFor(t *testing.T) {
	reg := commandregistry.New(clitext.NewMessages())
	if err := terminalcmd.Mount(reg, DaemonRuns(accountcmd.Needs{})); err != nil {
		t.Fatal(err)
	}
	_, err := reg.Dispatch(t.Context(), []string{"proxy", "command"})
	if _, refused := errors.AsType[*terminalcmd.OnlyError](err); !refused {
		t.Fatalf("error %v, want the command refused outside a terminal", err)
	}
}
