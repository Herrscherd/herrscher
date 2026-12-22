package cli

import (
	"errors"
	"testing"
	"time"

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
	return contracts.Family(session, contracts.RoleOperator, contracts.Leaf(list, contracts.EffectRead, noopHandler).Help(clitext.CmdHelpSessionList))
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

func TestAPluginLeafOverlappingARegisteredCommandIsRefusedWithATypedError(t *testing.T) {
	reg := NewRegistry(clitext.NewMessages())
	if err := reg.Add(mustCmd(contracts.New("session", "list").Do(nil))); err != nil {
		t.Fatalf("Add(session list): %v", err)
	}
	err := reg.Mount(contracts.PluginRoot(), sessionListFamily(t))
	if !errors.Is(err, errMountOverlap) {
		t.Fatalf("plugin mount over a registered command = %v, want errMountOverlap", err)
	}
	if specs := reg.tree.Specs(); len(specs) != 0 {
		t.Fatalf("a refused plugin mount left %v in the tree", specs)
	}
}

func TestAMountedLeafRunsUnderTheBoundItsFactsCarry(t *testing.T) {
	reg := NewRegistry(clitext.NewMessages())
	bounded, err := contracts.ParseName("bounded")
	if err != nil {
		t.Fatal(err)
	}
	plain, err := contracts.ParseName("plain")
	if err != nil {
		t.Fatal(err)
	}
	declared := 7 * time.Minute
	leaves := []contracts.TreeNode{
		contracts.Leaf(bounded, contracts.EffectRead, noopHandler).Role(contracts.RoleViewer).Bound(declared).Help(clitext.CmdHelpSessionList),
		contracts.Leaf(plain, contracts.EffectRead, noopHandler).Role(contracts.RoleViewer).Help(clitext.CmdHelpSessionList),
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
