package operatorterminal

import (
	"context"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/terminalcmd"
)

func TestTheClientPassesTheHostFlagToTheNamedHost(t *testing.T) {
	var received command.Input
	runs := refusedRuns(t)
	runs[terminalcmd.Key("plugin", terminalcmd.VerbList)] = func(_ context.Context, input command.Input) (contracts.Result, error) {
		received = input
		return contracts.DataResult("listed"), nil
	}
	reg, err := NewRegistry(clitext.NewMessages(), runs, i18n.English)
	if err != nil {
		t.Fatalf("the registry refused to start: %v", err)
	}
	input := command.Input{Args: map[string]string{terminalcmd.HostFlagParam: "/srv/herrscher"}}
	if _, err := reg.Run(authz.WithPrincipal(t.Context(), authz.Principal{ID: authz.LocalPrincipal}), []string{"plugin", terminalcmd.VerbList}, input); err != nil {
		t.Fatalf("plugin list with --host failed: %v", err)
	}
	if got := received.Get(terminalcmd.HostFlagParam); got != "/srv/herrscher" {
		t.Fatalf("the named host received %q, want /srv/herrscher", got)
	}
}
