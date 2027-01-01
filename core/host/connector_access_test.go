package host

import (
	"io/fs"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/connector"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
	"github.com/Herrscherd/herrscher/core/internal/commandregistry"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestEveryConnectorOperationCommandCarriesTheAccessItDeclares(t *testing.T) {
	conn := connectorstest.New(t, "record").Connector()
	reg := mountedConnectorRegistry(t, conn)
	operations := conn.Operations()
	if len(operations) == 0 {
		t.Fatal("the fake connector declares no operation")
	}
	for _, spec := range operations {
		want := spec.Access()
		if !want.Valid() {
			t.Fatalf("operation %q declares access %+v, want a resource and a level", spec.Name, want)
		}
		declared := mountedAccess(reg, conn.Family(), spec.Name)
		if declared == nil || *declared != want {
			t.Errorf("operation %q command access = %+v, want %+v from its declaration", spec.Name, declared, want)
		}
	}
}

func TestEveryDeclaredOperationAdmitsAtTheLevelOfItsEffect(t *testing.T) {
	levelOfEffect := map[contracts.Effect]contracts.Level{
		contracts.EffectRead:  contracts.LevelRead,
		contracts.EffectWrite: contracts.LevelWrite,
		contracts.EffectSend:  contracts.LevelSend,
		contracts.EffectAdmin: contracts.LevelAdmin,
	}
	conn := connectorstest.New(t, "record").Connector()
	reg := mountedConnectorRegistry(t, conn)
	covered := make(map[contracts.Effect]bool)
	for _, spec := range conn.Operations() {
		want, known := levelOfEffect[spec.Effect]
		if !known {
			t.Fatalf("operation %q declares effect %v, which has no level in this table", spec.Name, spec.Effect)
		}
		covered[spec.Effect] = true
		if got := spec.Access().Level; got != want {
			t.Errorf("operation %q declares level %v for effect %v, want %v", spec.Name, got, spec.Effect, want)
		}
		declared := mountedAccess(reg, conn.Family(), spec.Name)
		if declared == nil || declared.Level != want {
			t.Errorf("operation %q admits at level %v, want %v for effect %v", spec.Name, declared, want, spec.Effect)
		}
	}
	for effect := range levelOfEffect {
		if !covered[effect] {
			t.Errorf("no operation declares effect %v: the fixture does not exercise it", effect)
		}
	}
}

func mountedConnectorRegistry(t *testing.T, conn *connector.Connector) *cli.Registry {
	t.Helper()
	family := openConnectorFamily(t, testLanguage(), state.NewState(t.TempDir()+"/state.json"), t.TempDir(), nil, conn)
	node := family.commands.Node()
	messages, err := clitext.MessagesWithCatalogs(map[string]fs.FS{deskFamily: deskCatalog()})
	if err != nil {
		t.Fatal(err)
	}
	reg := commandregistry.New(messages)
	if err := reg.Mount(command.Native(), node); err != nil {
		t.Fatal(err)
	}
	reg.MarkCatalogFamily(family.family)
	return reg
}
