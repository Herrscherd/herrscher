package host

import (
	"io/fs"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestEveryConnectorOperationCommandCarriesTheAccessItDeclares(t *testing.T) {
	connector := connectorstest.New(t, "record").Connector()
	reg := mountedConnectorRegistry(t, connector)
	operations := connector.Operations()
	if len(operations) == 0 {
		t.Fatal("the fake connector declares no operation")
	}
	for _, spec := range operations {
		want := spec.Access()
		if !want.Valid() {
			t.Fatalf("operation %q declares access %+v, want a resource and a level", spec.Name, want)
		}
		declared := reg.AccessOf([]string{connector.Family(), spec.Name})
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
	connector := connectorstest.New(t, "record").Connector()
	reg := mountedConnectorRegistry(t, connector)
	covered := make(map[contracts.Effect]bool)
	for _, spec := range connector.Operations() {
		want, known := levelOfEffect[spec.Effect]
		if !known {
			t.Fatalf("operation %q declares effect %v, which has no level in this table", spec.Name, spec.Effect)
		}
		covered[spec.Effect] = true
		if got := spec.Access().Level; got != want {
			t.Errorf("operation %q declares level %v for effect %v, want %v", spec.Name, got, spec.Effect, want)
		}
		declared := reg.AccessOf([]string{connector.Family(), spec.Name})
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

func mountedConnectorRegistry(t *testing.T, connector *contracts.Connector) *cli.Registry {
	t.Helper()
	verbs := newConnectorVerbs(newHostMessages(), clitext.NewMessages(), func() i18n.Language { return i18n.English }, state.NewState(t.TempDir()+"/state.json"), t.TempDir(), nil, connector)
	node, err := verbs.node()
	if err != nil {
		t.Fatal(err)
	}
	messages, err := clitext.MessagesWithCatalogs(map[string]fs.FS{deskFamily: deskCatalog()})
	if err != nil {
		t.Fatal(err)
	}
	reg := cli.NewRegistry(messages)
	addListHelp(reg)
	if err := reg.Mount(contracts.Native(), node); err != nil {
		t.Fatal(err)
	}
	reg.MarkCatalogFamily(verbs.family)
	return reg
}
