package modelcatalog

import (
	"testing"
	"testing/fstest"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

const factsCatalogEntry = `[{"id":"claude.model.fast","description":"Fast","other":"Fast"}]`

func factsPlugin(kind string, manifest contracts.Manifest, catalog fstest.MapFS, models ...contracts.ModelSpec) contracts.Plugin {
	plugin := servingPlugin(kind, models...)
	plugin.Manifest.Maker = manifest.Maker
	plugin.Manifest.Access = manifest.Access
	plugin.Catalog = catalog
	return plugin
}

func catalogWithKey() fstest.MapFS {
	return fstest.MapFS{
		"en.json": {Data: []byte(factsCatalogEntry)},
		"fr.json": {Data: []byte(factsCatalogEntry)},
	}
}

func entryOf(t *testing.T, entries []Entry, id string) Entry {
	t.Helper()
	for idx := range entries {
		if entries[idx].ID == id {
			return entries[idx]
		}
	}
	t.Fatalf("model %s is not in the catalog", id)
	return Entry{}
}

func TestCatalogServesTheDeclaredMakerAndAccess(t *testing.T) {
	plugins := []contracts.Plugin{factsPlugin("acme", contracts.Manifest{Maker: "Acme", Access: contracts.AccessKey}, nil,
		contracts.ModelSpec{ID: "acme-1", Label: "Acme 1", Arg: "acme-1", Route: contracts.RouteNative})}
	entry := entryOf(t, Offered(plugins, contracts.PolicyAll, servedSources(t, plugins)), "acme-1")
	if entry.Maker != "Acme" || entry.Access != string(contracts.AccessKey) {
		t.Fatalf("maker %q, access %q; want Acme, key", entry.Maker, entry.Access)
	}
}

func TestCatalogServesNoMakerOrAccessThatIsNotDeclared(t *testing.T) {
	plugins := []contracts.Plugin{factsPlugin("acme", contracts.Manifest{}, nil,
		contracts.ModelSpec{ID: "acme-1", Label: "Acme 1", Arg: "acme-1", Route: contracts.RouteNative})}
	entry := entryOf(t, Offered(plugins, contracts.PolicyAll, servedSources(t, plugins)), "acme-1")
	if entry.Maker != "" || entry.Access != "" {
		t.Fatalf("maker %q, access %q; want none for an undeclared backend", entry.Maker, entry.Access)
	}
}

func TestCatalogRefusesAnInvalidAccessButKeepsTheModels(t *testing.T) {
	plugins := []contracts.Plugin{factsPlugin("acme", contracts.Manifest{Maker: "Acme", Access: "bogus"}, nil,
		contracts.ModelSpec{ID: "acme-1", Label: "Acme 1", Arg: "acme-1", Route: contracts.RouteNative})}
	entry := entryOf(t, Offered(plugins, contracts.PolicyAll, servedSources(t, plugins)), "acme-1")
	if entry.Access != "" || entry.Maker != "" {
		t.Fatalf("maker %q, access %q; want none when the facts are invalid", entry.Maker, entry.Access)
	}
	if entry.Label != "Acme 1" {
		t.Fatalf("model label %q; want the model kept", entry.Label)
	}
}

func TestCatalogKeepsTheTextsTheCatalogTranslates(t *testing.T) {
	plugins := []contracts.Plugin{factsPlugin("acme", contracts.Manifest{}, catalogWithKey(),
		contracts.ModelSpec{ID: "acme-1", Label: "Acme 1", Arg: "acme-1", Route: contracts.RouteNative, Description: "claude.model.fast"})}
	entry := entryOf(t, Offered(plugins, contracts.PolicyAll, servedSources(t, plugins)), "acme-1")
	if entry.Description != "claude.model.fast" {
		t.Fatalf("description %q; want the translated key kept", entry.Description)
	}
}

func TestCatalogDropsTheTextsOfAKeyTheCatalogLacks(t *testing.T) {
	plugins := []contracts.Plugin{factsPlugin("acme", contracts.Manifest{}, catalogWithKey(),
		contracts.ModelSpec{ID: "acme-1", Label: "Acme 1", Arg: "acme-1", Route: contracts.RouteNative, Description: "acme.model.missing", Role: "acme.role.missing"})}
	entry := entryOf(t, Offered(plugins, contracts.PolicyAll, servedSources(t, plugins)), "acme-1")
	if entry.Description != "" || entry.Role != "" {
		t.Fatalf("description %q, role %q; want none for keys the catalog lacks", entry.Description, entry.Role)
	}
	if entry.Label != "Acme 1" {
		t.Fatalf("model label %q; want the model kept", entry.Label)
	}
}
