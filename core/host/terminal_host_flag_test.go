package host

import (
	"context"
	"testing"

	"github.com/Herrscherd/herrscher/core/terminalcmd"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestTheClientPassesTheHostFlagToTheNamedHost(t *testing.T) {
	var received contracts.Input
	runs := refusedTerminalRuns(t)
	runs[terminalcmd.Key("plugin", verbList)] = func(_ context.Context, input contracts.Input) (contracts.Result, error) {
		received = input
		return contracts.DataResult("listed"), nil
	}
	reg, err := NewTerminalRegistry(clitext.NewMessages(), runs, i18n.English)
	if err != nil {
		t.Fatalf("the registry refused to start: %v", err)
	}
	input := contracts.Input{Args: map[string]string{terminalcmd.HostFlagParam: "/srv/herrscher"}}
	if _, err := reg.Run(WithLocalOperator(t.Context()), []string{"plugin", verbList}, input); err != nil {
		t.Fatalf("plugin list with --host failed: %v", err)
	}
	if got := received.Get(terminalcmd.HostFlagParam); got != "/srv/herrscher" {
		t.Fatalf("the named host received %q, want /srv/herrscher", got)
	}
}
