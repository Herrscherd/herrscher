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
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher-contracts/ui"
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

func installed(leaves []command.Facts, plugins ...plugin.Plugin) Installed {
	return NewInstalled(
		func() []plugin.Plugin { return plugins },
		func() []string { return nil },
		func() []command.Facts { return leaves },
	)
}

func newTestApps(t *testing.T, plugins ...plugin.Plugin) *Apps {
	t.Helper()
	return newTestAppsAmong(t, nil, plugins...)
}

func newTestAppsAmong(t *testing.T, leaves []command.Facts, plugins ...plugin.Plugin) *Apps {
	t.Helper()
	return NewApps(filepath.Join(t.TempDir(), "apps"), linkedPerson, installed(leaves, plugins...), slog.New(slog.DiscardHandler))
}

func newTestProfiles(t *testing.T) *Profiles {
	t.Helper()
	return NewProfiles(filepath.Join(t.TempDir(), "interface"), linkedPerson)
}

func mustName(t *testing.T, text string) command.Name {
	t.Helper()
	name, err := command.ParseName(text)
	if err != nil {
		t.Fatal(err)
	}
	return name
}

func leavesOf(t *testing.T, nodes ...command.TreeNode) []command.Facts {
	t.Helper()
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := reg.MountNative(nodes...); err != nil {
		t.Fatal(err)
	}
	return reg.Index().Leaves()
}

func noop(context.Context, command.Input) (contracts.Result, error) {
	return contracts.Result{}, nil
}

func drawingPlugin(t *testing.T, kind string, change func(*ui.Declaration)) plugin.Plugin {
	t.Helper()
	declaration := ui.Declaration{}
	change(&declaration)
	raw, err := json.Marshal(declaration)
	if err != nil {
		t.Fatal(err)
	}
	catalog := []byte(`[{"id":"` + kind + `.label","other":"label"}]`)
	return plugin.Plugin{
		Manifest: contracts.Manifest{Kind: kind},
		Catalog:  fstest.MapFS{"en.json": {Data: catalog}, "fr.json": {Data: catalog}},
		UI:       fstest.MapFS{ui.DeclarationFile: {Data: raw}},
	}
}

func reading(t *testing.T, kind string, verb ...string) plugin.Plugin {
	t.Helper()
	return drawingPlugin(t, kind, func(declaration *ui.Declaration) {
		declaration.Widgets = []ui.Widget{{
			ID: kind + ".count", Title: kind + ".label",
			Root: ui.Block{Type: ui.BlockStat, Bind: &ui.Binding{Verb: verb}},
		}}
	})
}

func running(t *testing.T, kind string, verb ...string) plugin.Plugin {
	t.Helper()
	return drawingPlugin(t, kind, func(declaration *ui.Declaration) {
		declaration.Palette = []ui.Action{{ID: kind + ".run", Label: kind + ".label", Run: verb}}
	})
}

func albumWithCatalog(t *testing.T, catalogs fstest.MapFS) plugin.Plugin {
	t.Helper()
	declared := drawingPlugin(t, "album", func(*ui.Declaration) {})
	declared.Catalog = catalogs
	return declared
}

func contributedAmong(leaves []command.Facts, contributed []string) []command.Facts {
	marked := slices.Clone(leaves)
	for index := range marked {
		marked[index].Contributed = slices.Contains(contributed, strings.Join(marked[index].Path, " "))
	}
	return marked
}

func drawnAmong(leaves []command.Facts, contributed []string, plugins []plugin.Plugin) []drawn {
	served, _ := checkInterfaces(verbsOf(contributedAmong(leaves, contributed), nil, plugins), plugins, slog.New(slog.DiscardHandler))
	return served
}

func kindsDrawn(leaves []command.Facts, contributed, hostedConnectors []string, plugins []plugin.Plugin) string {
	verbs := verbsOf(contributedAmong(leaves, contributed), hostedConnectors, plugins)
	served, _ := checkInterfaces(verbs, plugins, slog.New(slog.DiscardHandler))
	got := bundlesOf(served)
	kinds := make([]string, 0, len(got))
	for index := range got {
		kinds = append(kinds, got[index].Kind)
	}
	return strings.Join(kinds, ",")
}
