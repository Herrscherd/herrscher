package cli

import (
	"context"
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func mountSecretRegistry(t *testing.T) *Registry {
	t.Helper()
	reg := NewRegistry(clitext.NewMessages())
	var failures []error
	run := func(context.Context, contracts.Input) (contracts.Result, error) { return contracts.Result{}, nil }
	leaf := contracts.Leaf(TreeName("run", &failures), contracts.EffectRead, run).ValueParam("token", "a token", false).Secret()
	family := contracts.Family(TreeName("demo", &failures), contracts.RoleOperator, leaf)
	if err := reg.Mount(contracts.Native(), family); err != nil {
		t.Fatal(err)
	}
	if len(failures) > 0 {
		t.Fatal(failures)
	}
	return reg
}

func TestDeclaredSecretIsRedactedThroughTheIndexBuiltAtMount(t *testing.T) {
	reg := mountSecretRegistry(t)
	path := []string{"demo", "run"}
	input := contracts.Input{Args: map[string]string{"token": "s3cret"}}
	if !reg.Masks(path, input) {
		t.Fatal("a declared secret is not masked once mounted")
	}
	if got := reg.argv(path, input, true); !slices.Contains(got, RedactedValue) || slices.Contains(got, "s3cret") {
		t.Fatalf("redacted argv = %v, want the secret replaced", got)
	}
}

func TestTheShownIndexIsBuiltOnceAtMount(t *testing.T) {
	reg := mountSecretRegistry(t)
	path := []string{"demo", "run"}
	input := contracts.Input{Args: map[string]string{"token": "s3cret"}}
	const sentinel = "sentinel"
	reg.shown[sentinel] = shownMarks{}
	for range 3 {
		reg.Masks(path, input)
		reg.argv(path, input, true)
	}
	if _, kept := reg.shown[sentinel]; !kept {
		t.Fatal("the shown index was rebuilt while the registry answered a call, it is built once at mount")
	}
}
