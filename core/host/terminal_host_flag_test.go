package host

import (
	"context"
	"io"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestTheClientPassesTheHostFlagToTheNamedHost(t *testing.T) {
	var received contracts.Input
	runs := RefusedTerminals()
	runs[TerminalKey(nsPlugin, verbList)] = func(_ context.Context, input contracts.Input) (contracts.Result, error) {
		received = input
		return contracts.DataResult("listed"), nil
	}
	options := Options{Runtime: testRuntime(t), StatePath: t.TempDir() + "/s.json", DefaultCmd: "banyan", Language: i18n.English, Warnings: io.Discard, Terminal: runs}
	reg, err := NewRegistry(t.Context(), clitext.NewMessages(), NewMessages(), nil, options)
	if err != nil {
		t.Fatalf("the registry refused to start: %v", err)
	}
	input := contracts.Input{Args: map[string]string{HostFlagParam: "/srv/herrscher"}}
	if _, err := reg.Run(WithLocalOperator(t.Context()), []string{nsPlugin, verbList}, input); err != nil {
		t.Fatalf("plugin list with --host failed: %v", err)
	}
	if got := received.Get(HostFlagParam); got != "/srv/herrscher" {
		t.Fatalf("the named host received %q, want /srv/herrscher", got)
	}
}
