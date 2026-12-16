package cli

import (
	"context"
	"errors"
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func noopHandler(context.Context, contracts.Input) (contracts.Result, error) {
	return contracts.Result{}, nil
}

func mountedSessionList(t *testing.T) *Registry {
	t.Helper()
	reg := NewRegistry(clitext.NewMessages())
	session, err := contracts.ParseName("session")
	if err != nil {
		t.Fatal(err)
	}
	list, err := contracts.ParseName("list")
	if err != nil {
		t.Fatal(err)
	}
	family := contracts.Family(session, contracts.RoleOperator, contracts.Leaf(list, contracts.EffectRead, noopHandler))
	if err := reg.Mount(contracts.Native(), family); err != nil {
		t.Fatalf("Mount: %v", err)
	}
	return reg
}

func TestCheckRefusesAPathBothMountedAndListed(t *testing.T) {
	reg := mountedSessionList(t)
	err := reg.Index().Check([][]string{{"session", "list"}})
	if !errors.Is(err, errDuplicateCommand) {
		t.Fatalf("Check = %v, want errDuplicateCommand", err)
	}
}

func TestCheckRefusesAPathUnderAListedFamily(t *testing.T) {
	reg := mountedSessionList(t)
	err := reg.Index().Check([][]string{{"session"}})
	if !errors.Is(err, errDuplicateCommand) {
		t.Fatalf("Check = %v, want errDuplicateCommand for a listed family", err)
	}
}

func TestCheckAcceptsDisjointPaths(t *testing.T) {
	reg := mountedSessionList(t)
	if err := reg.Index().Check([][]string{{"session", "send"}}); err != nil {
		t.Fatalf("Check = %v, want nil", err)
	}
}

func TestIndexRefusesAMountedLeafGivenArgumentsItCannotParse(t *testing.T) {
	reg := mountedSessionList(t)
	path, input, ok, err := reg.Index().Resolve([]string{"session", "list", "extra"})
	if !errors.Is(err, errTreeArguments) {
		t.Fatalf("Resolve error = %v, want errTreeArguments", err)
	}
	if !ok || !slices.Equal(path, []string{"session", "list"}) {
		t.Fatalf("Resolve path = %v, %v, want session list", path, ok)
	}
	if _, found := input.Lookup("extra"); found || len(input.Args) != 0 || len(input.Rest) != 0 {
		t.Fatalf("Resolve input = %+v, want none", input)
	}
}

func TestIndexResolvesAMountedLeafGivenNoArgumentsToAnEmptyInput(t *testing.T) {
	reg := mountedSessionList(t)
	path, input, ok, err := reg.Index().Resolve([]string{"session", "list"})
	if err != nil || !ok || !slices.Equal(path, []string{"session", "list"}) {
		t.Fatalf("Resolve = %v, %v, %v, want session list without error", path, ok, err)
	}
	if len(input.Args) != 0 || len(input.Rest) != 0 {
		t.Fatalf("Resolve input = %+v, want empty", input)
	}
}

func TestIndexResolvesARegistryCommandLikeRegistryResolve(t *testing.T) {
	reg := NewRegistry(clitext.NewMessages())
	if err := reg.Add(mustCmd(contracts.New("chat", "post").Do(noopHandler))); err != nil {
		t.Fatal(err)
	}
	args := []string{"chat", "post", "hello"}
	wantPath, _, wantOK := reg.resolve(args)
	gotPath, _, gotOK, err := reg.Index().Resolve(args)
	if err != nil {
		t.Fatalf("Index.Resolve error = %v, want nil for a registry command", err)
	}
	if gotOK != wantOK || !slices.Equal(gotPath, wantPath) {
		t.Fatalf("Index.Resolve = %v, %v, registry resolve = %v, %v", gotPath, gotOK, wantPath, wantOK)
	}
}

func mountedLeafWithRequiredParam(t *testing.T) *Registry {
	t.Helper()
	reg := NewRegistry(clitext.NewMessages())
	probe, err := contracts.ParseName("probe")
	if err != nil {
		t.Fatal(err)
	}
	read, err := contracts.ParseName("read")
	if err != nil {
		t.Fatal(err)
	}
	leaf := contracts.Leaf(read, contracts.EffectRead, noopHandler).Param("name", "probe.name", true)
	if err := reg.Mount(contracts.Native(), contracts.Family(probe, contracts.RoleOperator, leaf)); err != nil {
		t.Fatalf("Mount: %v", err)
	}
	return reg
}

func TestIndexRefusesAMountedLeafWithoutItsRequiredArgument(t *testing.T) {
	reg := mountedLeafWithRequiredParam(t)
	path, input, ok, err := reg.Index().Resolve([]string{"probe", "read"})
	if !errors.Is(err, errMissingRequired) {
		t.Fatalf("Resolve error = %v, want errMissingRequired", err)
	}
	if !ok || !slices.Equal(path, []string{"probe", "read"}) {
		t.Fatalf("Resolve path = %v, %v, want probe read", path, ok)
	}
	if len(input.Args) != 0 {
		t.Fatalf("Resolve input = %+v, want none", input)
	}
}
