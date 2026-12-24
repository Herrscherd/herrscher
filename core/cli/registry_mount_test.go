package cli

import (
	"errors"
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
	clash := contracts.Family(
		mustName("session"), contracts.RoleOperator,
		contracts.Leaf(mustName("kill"), contracts.EffectWrite, noopHandler),
		contracts.Leaf(mustName("list"), contracts.EffectRead, noopHandler).Access(contracts.ResourceConnection),
	)
	err := reg.Mount(contracts.Native(), clash)
	if !errors.Is(err, contracts.ErrPathTaken) {
		t.Fatalf("Mount(clash) = %v, want contracts.ErrPathTaken", err)
	}
	specs := reg.tree.Specs()
	if len(specs) != 1 || specs[0].Path[len(specs[0].Path)-1] != "list" {
		t.Fatalf("a refused mount changed the tree, Specs = %v", specs)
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

func TestMountNativeStopsAtTheFirstRefusal(t *testing.T) {
	reg := NewRegistry(clitext.NewMessages())
	after := contracts.Family(mustName("after"), contracts.RoleOperator, contracts.Leaf(mustName("list"), contracts.EffectRead, noopHandler))
	if err := reg.MountNative(sessionListFamily(), sessionListFamily(), after); !errors.Is(err, contracts.ErrPathTaken) {
		t.Fatalf("MountNative = %v, want contracts.ErrPathTaken", err)
	}
	if _, mounted := reg.Index().Mounted([]string{"session", "list"}); !mounted {
		t.Error("the family before the refusal is not mounted")
	}
	if _, mounted := reg.Index().Mounted([]string{"after", "list"}); mounted {
		t.Error("the family after the refusal is mounted")
	}
}

func TestParseLeafReadsTheArgsOfOneVerb(t *testing.T) {
	leaf := contracts.Leaf(mustName("watch"), contracts.EffectRead, ParseOnly).ValueParam("name", "", true)
	input, err := ParseLeaf(clitext.NewMessages(), "session", "watch", leaf, []string{"--name", "work"})
	if err != nil {
		t.Fatal(err)
	}
	if got := input.Get("name"); got != "work" {
		t.Errorf("name = %q, want work", got)
	}
	if _, err := ParseLeaf(clitext.NewMessages(), "session", "watch", leaf, []string{"--other", "work"}); err == nil {
		t.Error("an undeclared flag is accepted")
	}
}
