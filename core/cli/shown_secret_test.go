package cli

import (
	"context"
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func mountSecretRegistry(t *testing.T) *Registry {
	t.Helper()
	reg := NewRegistry(clitext.NewMessages())
	var failures []error
	run := func(context.Context, command.Input) (contracts.Result, error) { return contracts.Result{}, nil }
	leaf := command.Leaf(TreeName("run", &failures), contracts.EffectRead, run).ValueParam("token", "a token", false).Secret()
	family := command.Family(TreeName("demo", &failures), contracts.RoleOperator, leaf)
	if err := reg.Mount(command.Native(), family); err != nil {
		t.Fatal(err)
	}
	if len(failures) > 0 {
		t.Fatal(failures)
	}
	return reg
}

func TestDeclaredSecretIsRedactedOnceMounted(t *testing.T) {
	reg := mountSecretRegistry(t)
	path := []string{"demo", "run"}
	input := command.Input{Args: map[string]string{"token": "s3cret"}}
	if !reg.Masks(path, input) {
		t.Fatal("a declared secret is not masked once mounted")
	}
	if got := reg.argv(path, input, true); !slices.Contains(got, RedactedValue) || slices.Contains(got, "s3cret") {
		t.Fatalf("redacted argv = %v, want the secret replaced", got)
	}
}
