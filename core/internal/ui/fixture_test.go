package ui

import (
	"context"
	"encoding/json"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

func linkedPerson(ctx context.Context) string {
	person, _ := strings.CutPrefix(authz.PrincipalFrom(ctx).ID, "chat:")
	if person == "alex" || person == "sam" {
		return person
	}
	return ""
}

func caller(person string) context.Context {
	return contracts.WithPrincipal(context.Background(), "chat:"+person)
}

func installed(leaves []contracts.Facts, plugins ...contracts.Plugin) Installed {
	return Installed{
		Plugins:    func() []contracts.Plugin { return plugins },
		Connectors: func() []string { return nil },
		Commands:   func() []contracts.Facts { return leaves },
	}
}

func newTestApps(t *testing.T, plugins ...contracts.Plugin) *Apps {
	t.Helper()
	return newTestAppsAmong(t, nil, plugins...)
}

func newTestAppsAmong(t *testing.T, leaves []contracts.Facts, plugins ...contracts.Plugin) *Apps {
	t.Helper()
	return NewApps(filepath.Join(t.TempDir(), "apps"), linkedPerson, installed(leaves, plugins...), slog.New(slog.DiscardHandler))
}

func newTestProfiles(t *testing.T) *Profiles {
	t.Helper()
	return NewProfiles(filepath.Join(t.TempDir(), "interface"), linkedPerson)
}

func mustName(t *testing.T, text string) contracts.Name {
	t.Helper()
	name, err := contracts.ParseName(text)
	if err != nil {
		t.Fatal(err)
	}
	return name
}

func leavesOf(t *testing.T, nodes ...contracts.TreeNode) []contracts.Facts {
	t.Helper()
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := reg.MountNative(nodes...); err != nil {
		t.Fatal(err)
	}
	return reg.Index().Leaves()
}

func noop(context.Context, contracts.Input) (contracts.Result, error) {
	return contracts.Result{}, nil
}

func drawingPlugin(t *testing.T, kind string, change func(*contracts.UIDeclaration)) contracts.Plugin {
	t.Helper()
	declaration := contracts.UIDeclaration{}
	change(&declaration)
	raw, err := json.Marshal(declaration)
	if err != nil {
		t.Fatal(err)
	}
	catalog := []byte(`[{"id":"` + kind + `.label","other":"label"}]`)
	return contracts.Plugin{
		Manifest: contracts.Manifest{Kind: kind},
		Catalog:  fstest.MapFS{"en.json": {Data: catalog}, "fr.json": {Data: catalog}},
		UI:       fstest.MapFS{contracts.UIDeclarationFile: {Data: raw}},
	}
}

func reading(t *testing.T, kind string, verb ...string) contracts.Plugin {
	t.Helper()
	return drawingPlugin(t, kind, func(declaration *contracts.UIDeclaration) {
		declaration.Widgets = []contracts.UIWidget{{
			ID: kind + ".count", Title: kind + ".label",
			Root: contracts.UIBlock{Type: contracts.BlockStat, Bind: &contracts.UIBinding{Verb: verb}},
		}}
	})
}

func running(t *testing.T, kind string, verb ...string) contracts.Plugin {
	t.Helper()
	return drawingPlugin(t, kind, func(declaration *contracts.UIDeclaration) {
		declaration.Palette = []contracts.UIAction{{ID: kind + ".run", Label: kind + ".label", Run: verb}}
	})
}

func pluginWithCatalog(t *testing.T, kind string, catalogs fstest.MapFS) contracts.Plugin {
	t.Helper()
	plugin := drawingPlugin(t, kind, func(*contracts.UIDeclaration) {})
	plugin.Catalog = catalogs
	return plugin
}

func contributedAmong(leaves []contracts.Facts, contributed []string) []contracts.Facts {
	marked := slices.Clone(leaves)
	for index := range marked {
		marked[index].Contributed = slices.Contains(contributed, strings.Join(marked[index].Path, " "))
	}
	return marked
}

func drawnAmong(leaves []contracts.Facts, contributed []string, plugins []contracts.Plugin) []drawn {
	served, _ := checkInterfaces(verbsOf(contributedAmong(leaves, contributed), nil, plugins), plugins, slog.New(slog.DiscardHandler))
	return served
}

func kindsDrawn(leaves []contracts.Facts, contributed, hostedConnectors []string, plugins []contracts.Plugin) string {
	verbs := verbsOf(contributedAmong(leaves, contributed), hostedConnectors, plugins)
	served, _ := checkInterfaces(verbs, plugins, slog.New(slog.DiscardHandler))
	got := bundlesOf(served)
	kinds := make([]string, 0, len(got))
	for index := range got {
		kinds = append(kinds, got[index].Kind)
	}
	return strings.Join(kinds, ",")
}
