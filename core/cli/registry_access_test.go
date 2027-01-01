package cli

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestSpecsCarryTheDeclaredAccess(t *testing.T) {
	reg := NewRegistry(clitext.NewMessages())
	post := command.Leaf(mustName("post"), contracts.EffectSend, noopHandler).Help(clitext.CmdParamHealthDeep).Access(contracts.ResourceConnection)
	if err := reg.Mount(command.Native(), command.Family(mustName("chat"), contracts.RoleMember, post)); err != nil {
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
