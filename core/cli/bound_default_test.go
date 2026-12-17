package cli_test

import (
	"context"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestUndeclaredBoundIsTheDefault(t *testing.T) {
	r := cli.NewRegistry(clitext.NewMessages())
	cmd, err := contracts.New("probe", "bound").Do(func(context.Context, contracts.Input) (contracts.Result, error) {
		return contracts.Result{}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err = r.Add(cmd); err != nil {
		t.Fatal(err)
	}
	specs, err := r.Specs(i18n.English)
	if err != nil {
		t.Fatal(err)
	}
	if len(specs) != 1 {
		t.Fatalf("Specs = %d entries, want 1", len(specs))
	}
	if specs[0].Bound != contracts.DefaultBound {
		t.Fatalf("Bound = %v, want %v", specs[0].Bound, contracts.DefaultBound)
	}
}
