package cli

import (
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func sessionListFamily(t *testing.T) contracts.TreeNode {
	t.Helper()
	session, err := contracts.ParseName("session")
	if err != nil {
		t.Fatal(err)
	}
	list, err := contracts.ParseName("list")
	if err != nil {
		t.Fatal(err)
	}
	return contracts.Family(session, contracts.RoleOperator, contracts.Leaf(list, contracts.EffectRead, noopHandler).Help(clitext.CmdHelpMCPList))
}

func TestMountRefusesAPathOverlappingARegisteredCommandAndLeavesTheTreeUnchanged(t *testing.T) {
	for _, registered := range [][]string{{"session", "list"}, {"session"}, {"session", "list", "all"}} {
		reg := NewRegistry(clitext.NewMessages())
		if err := reg.Add(mustCmd(contracts.New(registered...).Do(nil))); err != nil {
			t.Fatalf("Add(%v): %v", registered, err)
		}
		if err := reg.Mount(contracts.Native(), sessionListFamily(t)); !errors.Is(err, errMountOverlap) {
			t.Fatalf("Mount over %v = %v, want errMountOverlap", registered, err)
		}
		if specs := reg.tree.Specs(); len(specs) != 0 {
			t.Fatalf("a refused mount over %v left %v in the tree", registered, specs)
		}
	}
}
