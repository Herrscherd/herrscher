package host

import (
	"errors"
	"maps"
	"path/filepath"
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
)

func TestTheAddArgvHasTheSameInputInTheTerminalAndOnTheDaemon(t *testing.T) {
	fake := connectorstest.New(t, "drive")
	verbs := &connectorVerbs{service: connectors.NewService(connectors.Open(filepath.Join(t.TempDir(), "drives"), "drive"), fake.Connector())}
	args := []string{"pd", "--kind", connectorstest.KindKeyed, "--region", "eu", "--default"}

	terminal, err := ParseConnectorAdd(clitext.NewMessages(), fake.Connector(), args)
	if err != nil {
		t.Fatalf("terminal parse: %v", err)
	}
	_, daemon, err := cli.ParseNode(clitext.NewMessages(), verbs.addLeaf(newConnectorTree()), append([]string{verbAdd}, args...))
	if err != nil {
		t.Fatalf("daemon parse: %v", err)
	}
	if !sameInput(terminal, daemon) {
		t.Fatalf("terminal input %+v, daemon input %+v: want the same", terminal, daemon)
	}
}

func TestTheTerminalReadsSecretsFromEnvAndTheDaemonRefusesThem(t *testing.T) {
	fake := connectorstest.New(t, "drive")
	verbs := &connectorVerbs{service: connectors.NewService(connectors.Open(filepath.Join(t.TempDir(), "drives"), "drive"), fake.Connector())}

	input, err := ParseConnectorAdd(clitext.NewMessages(), fake.Connector(), []string{"pd", "--kind", connectorstest.KindKeyed, "--secret-env", "DRIVE_SECRET"})
	if err != nil {
		t.Fatalf("terminal parse of --secret-env: %v", err)
	}
	if got := input.Get(ConnectorSecretEnvParam("secret")); got != "DRIVE_SECRET" {
		t.Fatalf("secret env = %q, want DRIVE_SECRET", got)
	}

	for _, refused := range [][]string{{"--secret-env", "DRIVE_SECRET"}, {"--secret", "typed-value"}, {"--secret-env=DRIVE_SECRET"}} {
		if err := verbs.refuseUndeclaredAddFlags(refused); !errors.Is(err, errConnectorAddParameter) {
			t.Fatalf("daemon accepted %v: err = %v, want errConnectorAddParameter", refused, err)
		}
	}
	if err := verbs.refuseUndeclaredAddFlags([]string{"--region", "eu"}); err != nil {
		t.Fatalf("daemon refused the declared region: %v", err)
	}
}

func TestTheTerminalAddParsesWithItsRole(t *testing.T) {
	fake := connectorstest.New(t, "drive")
	node, err := terminalAddLeaf(fake.Connector())
	if err != nil {
		t.Fatalf("terminalAddLeaf: %v", err)
	}
	if _, _, err := cli.ParseNode(clitext.NewMessages(), node, []string{verbAdd, "pd", "--kind", connectorstest.KindKeyed}); err != nil {
		t.Fatalf("the terminal add leaf must carry a role: %v", err)
	}
}

func sameInput(a, b contracts.Input) bool {
	return a.JSON == b.JSON && maps.Equal(a.Args, b.Args) && slices.Equal(a.Rest, b.Rest)
}
