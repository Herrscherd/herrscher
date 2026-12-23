package cli

import (
	"context"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestReadOnlyAnswersWhatTheCommandDeclared(t *testing.T) {
	reg := NewRegistry(clitext.NewMessages())
	run := func(context.Context, contracts.Input) (contracts.Result, error) { return contracts.Result{}, nil }
	acme := contracts.Family(mustName("acme"), contracts.RoleMember,
		contracts.Leaf(mustName("peek"), contracts.EffectRead, run),
		contracts.Leaf(mustName("poke"), contracts.EffectWrite, run))
	if err := reg.Mount(contracts.Native(), acme); err != nil {
		t.Fatal(err)
	}
	if !reg.ReadOnly([]string{"acme", "peek"}) || reg.ReadOnly([]string{"acme", "poke"}) || reg.ReadOnly([]string{"acme", "gone"}) {
		t.Fatal("ReadOnly does not follow the declarations")
	}
}
