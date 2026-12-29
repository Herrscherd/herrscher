package uicmd

import (
	"context"
	"encoding/json"
	"log/slog"
	"path/filepath"
	"testing"
	"testing/fstest"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	contractsui "github.com/Herrscherd/herrscher-contracts/ui"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/ui"
)

const (
	albumCount = `{"widgets":[{"id":"album.count","title":"album.label","root":{"type":"stat","bind":{"verb":["album","count"]}}}]}`
	chessBoard = `{"declaration":{"widgets":[{"id":"chess.board","title":"chess.board.title","root":{"type":"markdown","text":"chess.board.text"}}]},"catalog":{"en":[{"id":"chess.board.title","other":"Board"},{"id":"chess.board.text","other":"Nothing yet."}]}}`
)

type rig struct {
	registry    *cli.Registry
	profilesDir string
}

func newRig(t *testing.T) *rig {
	t.Helper()
	dir := t.TempDir()
	built := &rig{registry: cli.NewRegistry(clitext.NewMessages()), profilesDir: filepath.Join(dir, "interface")}
	installed := ui.NewInstalled(
		func() []plugin.Plugin { return []plugin.Plugin{albumPlugin()} },
		func() []string { return nil },
		func() []command.Facts { return built.registry.Index().Leaves() },
	)
	log := slog.New(slog.DiscardHandler)
	alex := func(context.Context) string { return "alex" }
	apps := ui.NewApps(filepath.Join(dir, "apps"), alex, installed, log)
	if err := Mount(built.registry, Needs{
		Language:   func() i18n.Language { return i18n.French },
		Interfaces: ui.NewInterfaces(installed, apps, log),
		Apps:       apps,
		Profiles:   ui.NewProfiles(built.profilesDir, alex),
	}); err != nil {
		t.Fatalf("Mount: %v", err)
	}
	mountAlbum(t, built.registry)
	return built
}

func mountAlbum(t *testing.T, registry *cli.Registry) {
	t.Helper()
	var failures []error
	count := command.Leaf(cli.TreeName("count", &failures), contracts.EffectRead, func(context.Context, command.Input) (contracts.Result, error) {
		return contracts.Result{}, nil
	}).Access(contracts.ResourceConnection)
	node := command.Family(cli.TreeName("album", &failures), contracts.RoleOperator, count)
	if len(failures) > 0 {
		t.Fatal(failures)
	}
	if err := registry.Mount(command.PluginRoot(), node); err != nil {
		t.Fatal(err)
	}
}

func albumPlugin() plugin.Plugin {
	return plugin.Plugin{
		Manifest: contracts.Manifest{Kind: "album"},
		Catalog: fstest.MapFS{
			"en.json": {Data: []byte(`[{"id":"album.label","other":"Albums"},{"id":"album.count","zero":"no album","one":"{{.Count}} album","other":"{{.Count}} albums"}]`)},
			"fr.json": {Data: []byte(`[{"id":"album.label","other":"Albums fr"}]`)},
		},
		UI: fstest.MapFS{contractsui.DeclarationFile: {Data: []byte(albumCount)}},
	}
}

func (r *rig) run(t *testing.T, args map[string]string, path ...string) (string, error) {
	t.Helper()
	ctx := authz.WithPrincipal(t.Context(), authz.Principal{ID: authz.LocalPrincipal})
	result, err := r.registry.Run(ctx, append([]string{family}, path...), command.Input{Args: args})
	return cli.Render(clitext.NewMessages(), result, err, false, i18n.English)
}

func (r *rig) answer(t *testing.T, args map[string]string, path ...string) string {
	t.Helper()
	text, err := r.run(t, args, path...)
	if err != nil {
		t.Fatalf("ui %v = %v", path, err)
	}
	return text
}

func decoded[T any](t *testing.T, text string) T {
	t.Helper()
	var value T
	if err := json.Unmarshal([]byte(text), &value); err != nil {
		t.Fatalf("%q: %v", text, err)
	}
	return value
}
