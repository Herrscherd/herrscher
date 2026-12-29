package cli_test

import (
	"context"
	"io/fs"
	"testing"
	"testing/fstest"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
)

const fakeFamily = "fake"

const fakeEnglish = `[
 {"id": "fake.op.run", "description": "Help of the fake run", "other": "runs the fake"},
 {"id": "fake.setting.name", "description": "Help of the fake name", "other": "the name of the fake"}
]`

const fakeFrench = `[
 {"id": "fake.op.run", "description": "Aide du fake run", "other": "lance le fake"},
 {"id": "fake.setting.name", "description": "Aide du fake name", "other": "le nom du fake"}
]`

func fakeCatalog(french string) fs.FS {
	return fstest.MapFS{
		"en.json": {Data: []byte(fakeEnglish)},
		"fr.json": {Data: []byte(french)},
	}
}

func fakeRegistry(t *testing.T, french string) *cli.Registry {
	t.Helper()
	messages, err := clitext.MessagesWithCatalogs(map[string]fs.FS{fakeFamily: fakeCatalog(french)})
	if err != nil {
		t.Fatal(err)
	}
	reg := cli.NewRegistry(messages)
	var failures []error
	run := func(context.Context, command.Input) (contracts.Result, error) { return contracts.Result{}, nil }
	leaf := command.Leaf(cli.TreeName("run", &failures), contracts.EffectRead, run).Help("fake.op.run").
		Role(contracts.RoleOperator).Sessions(command.SessionAll).Stewards(command.SessionAll).
		Param("name", "fake.setting.name", true)
	family := command.Family(cli.TreeName(fakeFamily, &failures), contracts.RoleOperator, leaf)
	if err := reg.Mount(command.Native(), family); err != nil {
		t.Fatal(err)
	}
	reg.MarkCatalogFamily(fakeFamily)
	if len(failures) > 0 {
		t.Fatal(failures)
	}
	return reg
}

func TestAConnectorFamilyTakesItsKeysFromItsOwnCatalog(t *testing.T) {
	reg := fakeRegistry(t, fakeFrench)
	specs, err := reg.Specs(i18n.English)
	if err != nil {
		t.Fatalf("Specs: %v", err)
	}
	if len(specs) != 1 || specs[0].Params[0].Help != "the name of the fake" {
		t.Fatalf("Specs = %+v, want the connector's own text for its parameter", specs)
	}
	texts := clitext.HostTexts{i18n.English: nil, i18n.French: nil}
	if err := reg.Index().Check(texts); err != nil {
		t.Fatalf("Check with the connector's own catalog: %v", err)
	}
}

func TestAConnectorFamilyWithAMissingKeyIsRefusedAtCheck(t *testing.T) {
	reg := fakeRegistry(t, `[{"id": "fake.op.run", "description": "Aide", "other": "lance"}]`)
	texts := clitext.HostTexts{i18n.English: nil, i18n.French: nil}
	if err := reg.Index().Check(texts); err == nil {
		t.Fatal("Check passed with a parameter key missing in French")
	}
}
