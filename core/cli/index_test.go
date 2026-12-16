package cli_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func noopHandler(context.Context, contracts.Input) (contracts.Result, error) {
	return contracts.Result{}, nil
}

func mountedSessionList(t *testing.T) *cli.Registry {
	t.Helper()
	reg := cli.NewRegistry(clitext.NewMessages())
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
	if !errors.Is(err, cli.ErrIndexCollision) {
		t.Fatalf("Check = %v, want ErrIndexCollision", err)
	}
}

func TestCheckAcceptsDisjointPaths(t *testing.T) {
	reg := mountedSessionList(t)
	if err := reg.Index().Check([][]string{{"session", "send"}}); err != nil {
		t.Fatalf("Check = %v, want nil", err)
	}
}

func TestIndexResolvesAMountedLeafBeforeTheRegistry(t *testing.T) {
	reg := mountedSessionList(t)
	path, _, ok := reg.Index().Resolve([]string{"session", "list", "extra"})
	if !ok || !slices.Equal(path, []string{"session", "list"}) {
		t.Fatalf("Resolve = %v, %v, want session list", path, ok)
	}
}

func TestIndexResolvesARegistryCommandLikeRegistryResolve(t *testing.T) {
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := reg.Add(mustCmd(contracts.New("chat", "post").Do(noopHandler))); err != nil {
		t.Fatal(err)
	}
	args := []string{"chat", "post", "hello"}
	wantPath, _, wantOK := reg.Resolve(args)
	gotPath, _, gotOK := reg.Index().Resolve(args)
	if gotOK != wantOK || !slices.Equal(gotPath, wantPath) {
		t.Fatalf("Index.Resolve = %v, %v, Registry.Resolve = %v, %v", gotPath, gotOK, wantPath, wantOK)
	}
}
