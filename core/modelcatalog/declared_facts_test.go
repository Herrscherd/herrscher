package modelcatalog

import (
	"testing"
	"testing/fstest"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/plugin"
)

const factsCatalogEntry = `[{"id":"acme.model.fast","description":"Fast","other":"Fast"}]`

func factsPlugin(manifest contracts.Manifest, catalog fstest.MapFS, models ...contracts.ModelSpec) plugin.Plugin {
	declared := servingPlugin("acme", models...)
	declared.Manifest.Maker = manifest.Maker
	declared.Manifest.Access = manifest.Access
	declared.Catalog = catalog
	return declared
}

func catalogWithKey() fstest.MapFS {
	return fstest.MapFS{
		"en.json": {Data: []byte(factsCatalogEntry)},
		"fr.json": {Data: []byte(factsCatalogEntry)},
	}
}

func onlyEntry(t *testing.T, entries []Entry) Entry {
	t.Helper()
	if len(entries) != 1 {
		t.Fatalf("the catalog offers %d models, want 1", len(entries))
	}
	return entries[0]
}

func TestCatalogServesTheDeclaredMakerAndAccess(t *testing.T) {
	plugins := []plugin.Plugin{factsPlugin(contracts.Manifest{Maker: "Acme", Access: contracts.AccessKey}, nil,
		contracts.ModelSpec{ID: "acme-1", Label: "Acme 1", Arg: "acme-1", Route: contracts.RouteNative})}
	entry := onlyEntry(t, Offered(plugins, contracts.PolicyAll, servedSources(t, plugins)))
	if entry.Maker != "Acme" || entry.Access != string(contracts.AccessKey) {
		t.Fatalf("maker %q, access %q; want Acme, key", entry.Maker, entry.Access)
	}
}

func TestCatalogServesNoMakerOrAccessThatIsNotDeclared(t *testing.T) {
	plugins := []plugin.Plugin{factsPlugin(contracts.Manifest{}, nil,
		contracts.ModelSpec{ID: "acme-1", Label: "Acme 1", Arg: "acme-1", Route: contracts.RouteNative})}
	entry := onlyEntry(t, Offered(plugins, contracts.PolicyAll, servedSources(t, plugins)))
	if entry.Maker != "" || entry.Access != "" {
		t.Fatalf("maker %q, access %q; want none for an undeclared backend", entry.Maker, entry.Access)
	}
}

func TestCatalogRefusesAnInvalidAccessButKeepsTheModels(t *testing.T) {
	plugins := []plugin.Plugin{factsPlugin(contracts.Manifest{Maker: "Acme", Access: "bogus"}, nil,
		contracts.ModelSpec{ID: "acme-1", Label: "Acme 1", Arg: "acme-1", Route: contracts.RouteNative})}
	entry := onlyEntry(t, Offered(plugins, contracts.PolicyAll, servedSources(t, plugins)))
	if entry.Access != "" || entry.Maker != "" {
		t.Fatalf("maker %q, access %q; want none when the facts are invalid", entry.Maker, entry.Access)
	}
	if entry.Label != "Acme 1" {
		t.Fatalf("model label %q; want the model kept", entry.Label)
	}
}

func TestCatalogKeepsTheTextsTheCatalogTranslates(t *testing.T) {
	plugins := []plugin.Plugin{factsPlugin(contracts.Manifest{}, catalogWithKey(),
		contracts.ModelSpec{ID: "acme-1", Label: "Acme 1", Arg: "acme-1", Route: contracts.RouteNative, Description: "acme.model.fast"})}
	entry := onlyEntry(t, Offered(plugins, contracts.PolicyAll, servedSources(t, plugins)))
	if entry.Description != "acme.model.fast" {
		t.Fatalf("description %q; want the translated key kept", entry.Description)
	}
}

func TestCatalogDropsTheTextsOfAKeyTheCatalogLacks(t *testing.T) {
	plugins := []plugin.Plugin{factsPlugin(contracts.Manifest{}, catalogWithKey(),
		contracts.ModelSpec{ID: "acme-1", Label: "Acme 1", Arg: "acme-1", Route: contracts.RouteNative, Description: "acme.model.missing", Role: "acme.role.missing"})}
	entry := onlyEntry(t, Offered(plugins, contracts.PolicyAll, servedSources(t, plugins)))
	if entry.Description != "" || entry.Role != "" {
		t.Fatalf("description %q, role %q; want none for keys the catalog lacks", entry.Description, entry.Role)
	}
	if entry.Label != "Acme 1" {
		t.Fatalf("model label %q; want the model kept", entry.Label)
	}
}
