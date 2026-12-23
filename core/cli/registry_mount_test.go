package cli

import (
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func sessionListFamily() contracts.TreeNode {
	return contracts.Family(mustName("session"), contracts.RoleOperator, contracts.Leaf(mustName("list"), contracts.EffectRead, noopHandler).Access(contracts.ResourceConnection))
}

func TestARefusedMountLeavesTheTreeUnchanged(t *testing.T) {
	reg := NewRegistry(clitext.NewMessages())
	if err := reg.Mount(contracts.Native(), sessionListFamily()); err != nil {
		t.Fatal(err)
	}
	if err := reg.Mount(contracts.Native(), sessionListFamily()); err == nil {
		t.Fatal("a second mount of session list was accepted")
	}
	if specs := reg.tree.Specs(); len(specs) != 1 {
		t.Fatalf("a refused mount changed the tree: %v", specs)
	}
}

func TestAMountedLeafRunsUnderTheBoundItsFactsCarry(t *testing.T) {
	reg := NewRegistry(clitext.NewMessages())
	declared := 7 * time.Minute
	leaves := []contracts.TreeNode{
		contracts.Leaf(mustName("bounded"), contracts.EffectRead, noopHandler).Role(contracts.RoleViewer).Bound(declared),
		contracts.Leaf(mustName("plain"), contracts.EffectRead, noopHandler).Role(contracts.RoleViewer),
	}
	for _, leaf := range leaves {
		if err := reg.Mount(contracts.Native(), leaf); err != nil {
			t.Fatalf("Mount: %v", err)
		}
	}
	for path, want := range map[string]time.Duration{"bounded": declared, "plain": contracts.DefaultBound} {
		if got := reg.DeclaredBound([]string{path}); got != want {
			t.Errorf("DeclaredBound(%s) = %v, want %v", path, got, want)
		}
	}
}
