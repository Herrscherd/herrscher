package cli

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestTheRegistryReturnsTheAccessEachCommandDeclares(t *testing.T) {
	reg := NewRegistry(clitext.NewMessages())
	chat := contracts.Family(mustName("chat"), contracts.RoleMember,
		contracts.Leaf(mustName("post"), contracts.EffectSend, noopHandler).Access(contracts.ResourceConnection),
		contracts.Leaf(mustName("list"), contracts.EffectRead, noopHandler))
	if err := reg.Mount(contracts.Native(), chat); err != nil {
		t.Fatal(err)
	}
	access := reg.AccessOf([]string{"chat", "post"})
	if access == nil || access.Resource != contracts.ResourceConnection || access.Level != contracts.LevelSend {
		t.Fatalf("AccessOf(chat post) = %+v, want the connection send it declares", access)
	}
	if reg.AccessOf([]string{"chat", "list"}) != nil {
		t.Fatal("AccessOf(chat list) is set, want nil for a command that declares no access")
	}
	if reg.AccessOf([]string{"chat"}) != nil {
		t.Fatal("AccessOf(chat) is set, want nil for a path naming no command")
	}
}

func TestSpecsCarryTheDeclaredAccess(t *testing.T) {
	reg := NewRegistry(clitext.NewMessages())
	post := contracts.Leaf(mustName("post"), contracts.EffectSend, noopHandler).Help(clitext.CmdHelpHealthDeep).Access(contracts.ResourceConnection)
	if err := reg.Mount(contracts.Native(), contracts.Family(mustName("chat"), contracts.RoleMember, post)); err != nil {
		t.Fatal(err)
	}
	specs, err := reg.Specs(i18n.English)
	if err != nil {
		t.Fatal(err)
	}
	if len(specs) != 1 || specs[0].Access == nil || *specs[0].Access != (contracts.Access{Resource: contracts.ResourceConnection, Level: contracts.LevelSend}) {
		t.Fatalf("Specs() = %+v, want the declared access on the spec", specs)
	}
}
