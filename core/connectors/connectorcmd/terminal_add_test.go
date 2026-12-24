package connectorcmd

import (
	"errors"
	"maps"
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
)

func TestTheAddArgvHasTheSameInputInTheTerminalAndOnTheDaemon(t *testing.T) {
	fake := connectorstest.New(t, "drive")
	commands := commandsOf(t, i18n.English, fake.Connector())
	args := []string{"pd", "--kind", connectorstest.KindKeyed, "--region", "eu", "--default"}

	terminal, err := ParseTerminalAdd(clitext.NewMessages(), fake.Connector(), args)
	if err != nil {
		t.Fatalf("terminal parse: %v", err)
	}
	_, daemon, err := cli.ParseNode(clitext.NewMessages(), commands.addLeaf(newTreeBuilder()), append([]string{VerbAdd}, args...))
	if err != nil {
		t.Fatalf("daemon parse: %v", err)
	}
	if !maps.Equal(terminal.Args, daemon.Args) || !slices.Equal(terminal.Rest, daemon.Rest) || terminal.JSON != daemon.JSON {
		t.Fatalf("terminal input %+v, daemon input %+v: want the same", terminal, daemon)
	}
}

func TestTheTerminalReadsSecretsFromEnvAndTheDaemonRefusesThem(t *testing.T) {
	fake := connectorstest.New(t, "drive")
	commands := commandsOf(t, i18n.English, fake.Connector())

	input, err := ParseTerminalAdd(clitext.NewMessages(), fake.Connector(), []string{"pd", "--kind", connectorstest.KindKeyed, "--secret-env", "DRIVE_SECRET"})
	if err != nil {
		t.Fatalf("terminal parse of --secret-env: %v", err)
	}
	if got := input.Get(SecretEnvParam("secret")); got != "DRIVE_SECRET" {
		t.Fatalf("secret env = %q, want DRIVE_SECRET", got)
	}

	for _, refused := range [][]string{{"--secret-env", "DRIVE_SECRET"}, {"--secret", "typed-value"}, {"--secret-env=DRIVE_SECRET"}} {
		if err := commands.refuseUndeclaredAddFlags(refused); !errors.Is(err, errAddParameter) {
			t.Fatalf("daemon accepted %v: err = %v, want errAddParameter", refused, err)
		}
	}
	if err := commands.refuseUndeclaredAddFlags([]string{"--region", "eu"}); err != nil {
		t.Fatalf("daemon refused the declared region: %v", err)
	}
}

func TestTheTerminalAddParsesWithItsRole(t *testing.T) {
	fake := connectorstest.New(t, "drive")
	node, err := terminalAddLeaf(fake.Connector())
	if err != nil {
		t.Fatalf("terminalAddLeaf: %v", err)
	}
	if _, _, err := cli.ParseNode(clitext.NewMessages(), node, []string{VerbAdd, "pd", "--kind", connectorstest.KindKeyed}); err != nil {
		t.Fatalf("the terminal add leaf must carry a role: %v", err)
	}
}
