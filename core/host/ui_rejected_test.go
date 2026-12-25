package host

import (
	"log/slog"
	"strings"
	"testing"
	"testing/fstest"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/healthcheck"
)

func TestARejectedInterfaceIsToldWithItsReason(t *testing.T) {
	for name, tc := range rejectedInterfaceCases(t) {
		t.Run(name, func(t *testing.T) {
			plugins := []contracts.Plugin{tc.plugin}
			_, rejected := uiServedBy(uiVerbs(tc.leaves, nil, plugins), plugins, slog.New(slog.DiscardHandler))
			want := healthcheck.RejectedInterface{Kind: "album", Code: tc.want}
			if len(rejected) != 1 || rejected[0] != want {
				t.Fatalf("rejected = %+v, want %+v", rejected, want)
			}
		})
	}
}

type rejectedInterfaceCase struct {
	leaves []contracts.Facts
	plugin contracts.Plugin
	want   contracts.Code
}

func rejectedInterfaceCases(t *testing.T) map[string]rejectedInterfaceCase {
	t.Helper()
	return map[string]rejectedInterfaceCase{
		"broken ui.json": {
			plugin: uiDeclarationPlugin(t, "album", []byte("{")),
			want:   contracts.CodeHealthInterfaceDeclaration,
		},
		"text missing from the catalog": {
			plugin: uiTextPlugin(t, "album", []byte("[]")),
			want:   contracts.CodeHealthInterfaceText,
		},
		"catalog unreadable": {
			plugin: uiCatalogPlugin(t, "album", fstest.MapFS{"en.json": {Data: []byte("not json")}}),
			want:   contracts.CodeHealthInterfaceCatalog,
		},
		"catalog too large": {
			plugin: uiCatalogPlugin(t, "album", fstest.MapFS{"en.json": {Data: []byte(strings.Repeat(" ", uiCatalogMaxBytes+1))}}),
			want:   contracts.CodeHealthInterfaceCatalog,
		},
		"verb not declared": {
			plugin: uiBinding(t, "album", "album", "missing"),
			want:   contracts.CodeHealthInterfaceVerb,
		},
		"native verb out of reach": {
			leaves: leavesOf(t, contracts.Leaf(mustName(t, "usage"), contracts.EffectRead, uiNoop).Role(contracts.RoleViewer)),
			plugin: uiBinding(t, "album", "usage"),
			want:   contracts.CodeHealthInterfaceVerb,
		},
	}
}

func TestAServedInterfaceIsNotRejected(t *testing.T) {
	_, rejected := uiServedBy(nil, []contracts.Plugin{uiTestPlugin(t, "album", func(*contracts.UIDeclaration) {})}, slog.New(slog.DiscardHandler))
	if len(rejected) != 0 {
		t.Fatalf("rejected = %+v, want none", rejected)
	}
}

func uiDeclarationPlugin(t *testing.T, kind string, declaration []byte) contracts.Plugin {
	t.Helper()
	plugin := uiTestPlugin(t, kind, func(*contracts.UIDeclaration) {})
	plugin.UI = fstest.MapFS{contracts.UIDeclarationFile: {Data: declaration}}
	return plugin
}

func uiTextPlugin(t *testing.T, kind string, catalog []byte) contracts.Plugin {
	t.Helper()
	plugin := uiTestPlugin(t, kind, func(declaration *contracts.UIDeclaration) {
		declaration.Widgets = []contracts.UIWidget{{ID: kind + ".count", Title: kind + ".label", Root: contracts.UIBlock{Type: contracts.BlockStat}}}
	})
	plugin.Catalog = fstest.MapFS{"en.json": {Data: catalog}}
	return plugin
}
