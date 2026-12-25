package ui

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/protocol"

	"github.com/Herrscherd/herrscher/core/internal/authz"
)

func TestContributionsKeepAnInterfaceBoundToItsOwnOrAReadVerbOpenedToIt(t *testing.T) {
	leaves := leavesOf(
		t,
		contracts.Family(mustName(t, "album"), contracts.RoleOperator, contracts.Leaf(mustName(t, "count"), contracts.EffectRead, noop)),
		contracts.Leaf(mustName(t, "health"), contracts.EffectRead, noop).Role(contracts.RoleOperator).Reach(contracts.UIReachAll()),
		contracts.Family(mustName(t, "memory"), contracts.RoleOperator, contracts.Leaf(mustName(t, "search"), contracts.EffectRead, noop).Reach(contracts.UIReachAll())),
	)
	plugins := []contracts.Plugin{
		reading(t, "album", "album", "count"),
		reading(t, "native", "health"),
		reading(t, "recall", "memory", "search"),
		{Manifest: contracts.Manifest{Kind: "plain"}},
	}
	if got := kindsDrawn(leaves, []string{"album count", "memory search"}, nil, plugins); got != "album,native,recall" {
		t.Fatalf("contributions = %q, want album, native and recall", got)
	}
}

func TestContributionsLeaveOutAnInterfaceBoundToAnotherPluginsVerb(t *testing.T) {
	leaves := leavesOf(t, contracts.Family(mustName(t, "album"), contracts.RoleOperator, contracts.Leaf(mustName(t, "count"), contracts.EffectRead, noop)))
	plugins := []contracts.Plugin{
		{Manifest: contracts.Manifest{Kind: "album"}},
		reading(t, "thief", "album", "count"),
	}
	if got := kindsDrawn(leaves, []string{"album count"}, nil, plugins); got != "" {
		t.Fatalf("contributions = %q, want none", got)
	}
}

func TestContributionsLeaveOutAnActionOnANativeVerbOfThePluginsKind(t *testing.T) {
	leaves := leavesOf(t, contracts.Family(mustName(t, "session"), contracts.RoleOperator, contracts.Leaf(mustName(t, "new"), contracts.EffectWrite, noop)))
	plugins := []contracts.Plugin{running(t, "session", "session", "new")}
	if got := kindsDrawn(leaves, nil, nil, plugins); got != "" {
		t.Fatalf("contributions = %q, want none: a native verb belongs to no plugin", got)
	}
}

func TestContributionsFollowTheReachOfANativeVerb(t *testing.T) {
	cases := map[string]struct {
		leaves []contracts.Facts
		plugin contracts.Plugin
		want   string
	}{
		"read opened to all":                     {leavesOf(t, contracts.Leaf(mustName(t, "health"), contracts.EffectRead, noop).Role(contracts.RoleOperator).Reach(contracts.UIReachAll())), reading(t, "native", "health"), "native"},
		"read not opened":                        {leavesOf(t, contracts.Leaf(mustName(t, "health"), contracts.EffectRead, noop).Role(contracts.RoleOperator)), reading(t, "native", "health"), ""},
		"read opened to another plugin":          {leavesOf(t, contracts.Leaf(mustName(t, "health"), contracts.EffectRead, noop).Role(contracts.RoleOperator).Reach(contracts.UIReachPlugins("other"))), reading(t, "native", "health"), ""},
		"read opened to the plugin by name":      {leavesOf(t, contracts.Leaf(mustName(t, "health"), contracts.EffectRead, noop).Role(contracts.RoleOperator).Reach(contracts.UIReachPlugins("native"))), reading(t, "native", "health"), "native"},
		"read opened to nobody":                  {leavesOf(t, contracts.Leaf(mustName(t, "health"), contracts.EffectRead, noop).Role(contracts.RoleOperator).Reach(contracts.UIReachNone())), reading(t, "native", "health"), ""},
		"write opened to all, read by a binding": {leavesOf(t, contracts.Leaf(mustName(t, "health"), contracts.EffectWrite, noop).Role(contracts.RoleOperator).Reach(contracts.UIReachAll())), reading(t, "native", "health"), ""},
		"write opened to all, run by an action":  {leavesOf(t, contracts.Leaf(mustName(t, "health"), contracts.EffectWrite, noop).Role(contracts.RoleOperator).Reach(contracts.UIReachAll())), running(t, "native", "health"), "native"},
		"write not opened, run by an action":     {leavesOf(t, contracts.Leaf(mustName(t, "health"), contracts.EffectWrite, noop).Role(contracts.RoleOperator)), running(t, "native", "health"), ""},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if got := kindsDrawn(tc.leaves, nil, nil, []contracts.Plugin{tc.plugin}); got != tc.want {
				t.Fatalf("contributions = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestContributionsKeepAnActionOnTheConnectorOfThePlugin(t *testing.T) {
	leaves := leavesOf(t, contracts.Family(mustName(t, "gdrive"), contracts.RoleOperator, contracts.Leaf(mustName(t, "connect"), contracts.EffectWrite, noop)))
	plugin := running(t, "drive", "gdrive", "connect")
	plugin.Connector = contracts.NewConnector[struct{}]("gdrive", nil, nil)
	if got := kindsDrawn(leaves, nil, []string{"gdrive"}, []contracts.Plugin{plugin}); got != "drive" {
		t.Fatalf("contributions = %q, want drive", got)
	}
}

func TestContributionsLeaveOutAnActionOnTheFamilyOfAConnectorTheDaemonRefused(t *testing.T) {
	leaves := leavesOf(t, contracts.Family(mustName(t, "session"), contracts.RoleOperator, contracts.Leaf(mustName(t, "new"), contracts.EffectWrite, noop)))
	plugin := running(t, "drive", "session", "new")
	plugin.Connector = contracts.NewConnector[struct{}]("session", nil, nil)
	if got := kindsDrawn(leaves, nil, nil, []contracts.Plugin{plugin}); got != "" {
		t.Fatalf("contributions = %q, want none: a refused connector owns no verb", got)
	}
}

func TestARejectedInterfaceIsToldWithItsReason(t *testing.T) {
	for name, tc := range rejectedInterfaceCases(t) {
		t.Run(name, func(t *testing.T) {
			plugins := []contracts.Plugin{tc.plugin}
			_, rejected := checkInterfaces(verbsOf(tc.leaves, nil, plugins), plugins, slog.New(slog.DiscardHandler))
			want := Rejected{Kind: "album", Code: tc.want}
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
			plugin: pluginDeclaring(t, "album", []byte("{")),
			want:   contracts.CodeHealthInterfaceDeclaration,
		},
		"text missing from the catalog": {
			plugin: pluginWithWidgetText(t, "album", []byte("[]")),
			want:   contracts.CodeHealthInterfaceText,
		},
		"catalog unreadable": {
			plugin: pluginWithCatalog(t, "album", fstest.MapFS{"en.json": {Data: []byte("not json")}}),
			want:   contracts.CodeHealthInterfaceCatalog,
		},
		"catalog too large": {
			plugin: pluginWithCatalog(t, "album", fstest.MapFS{"en.json": {Data: []byte(strings.Repeat(" ", catalogMaxBytes+1))}}),
			want:   contracts.CodeHealthInterfaceCatalog,
		},
		"verb not declared": {
			plugin: reading(t, "album", "album", "missing"),
			want:   contracts.CodeHealthInterfaceVerb,
		},
		"native verb out of reach": {
			leaves: leavesOf(t, contracts.Leaf(mustName(t, "usage"), contracts.EffectRead, noop).Role(contracts.RoleViewer)),
			plugin: reading(t, "album", "usage"),
			want:   contracts.CodeHealthInterfaceVerb,
		},
	}
}

func TestAServedInterfaceIsNotRejected(t *testing.T) {
	_, rejected := checkInterfaces(nil, []contracts.Plugin{drawingPlugin(t, "album", func(*contracts.UIDeclaration) {})}, slog.New(slog.DiscardHandler))
	if len(rejected) != 0 {
		t.Fatalf("rejected = %+v, want none", rejected)
	}
}

func pluginDeclaring(t *testing.T, kind string, declaration []byte) contracts.Plugin {
	t.Helper()
	plugin := drawingPlugin(t, kind, func(*contracts.UIDeclaration) {})
	plugin.UI = fstest.MapFS{contracts.UIDeclarationFile: {Data: declaration}}
	return plugin
}

func pluginWithWidgetText(t *testing.T, kind string, catalog []byte) contracts.Plugin {
	t.Helper()
	plugin := drawingPlugin(t, kind, func(declaration *contracts.UIDeclaration) {
		declaration.Widgets = []contracts.UIWidget{{ID: kind + ".count", Title: kind + ".label", Root: contracts.UIBlock{Type: contracts.BlockStat}}}
	})
	plugin.Catalog = fstest.MapFS{"en.json": {Data: catalog}}
	return plugin
}

func TestAppsBindOnlyToReadsOpenToEveryInterface(t *testing.T) {
	leaves := leavesOf(
		t,
		contracts.Family(mustName(t, "album"), contracts.RoleOperator, contracts.Leaf(mustName(t, "count"), contracts.EffectRead, noop)),
		contracts.Family(mustName(t, "ui"), contracts.RoleOperator, contracts.Group(mustName(t, "prefs"), contracts.Leaf(mustName(t, "set"), contracts.EffectWrite, noop))),
		contracts.Family(mustName(t, "session"), contracts.RoleOperator, contracts.Leaf(mustName(t, "list"), contracts.EffectRead, noop).Reach(contracts.UIReachAll())),
		contracts.Family(mustName(t, "memory"), contracts.RoleOperator, contracts.Leaf(mustName(t, "list"), contracts.EffectRead, noop)),
		contracts.Family(mustName(t, "memo"), contracts.RoleOperator, contracts.Leaf(mustName(t, "put"), contracts.EffectWrite, noop).Reach(contracts.UIReachAll())),
		contracts.Family(
			mustName(t, "notes"), contracts.RoleOperator,
			contracts.Leaf(mustName(t, "find"), contracts.EffectRead, noop).Reach(contracts.UIReachPlugins("chess")),
			contracts.Leaf(mustName(t, "probe"), contracts.EffectRead, noop).Reach(contracts.UIReachPlugins("*", "chess")),
		),
	)
	cases := []struct {
		name    string
		block   string
		refused bool
	}{
		{"an action runs a verb", `{"type":"button","actions":[{"id":"chess.board.save","label":"chess.board.title","run":["ui","prefs","set"]}]}`, true},
		{"a binding reads a write verb", `{"type":"markdown","text":"chess.board.text","bind":{"verb":["ui","prefs","set"]}}`, true},
		{"a binding reads a verb of a plugin", `{"type":"markdown","text":"chess.board.text","bind":{"verb":["album","count"]}}`, true},
		{"a binding reads a write verb open to every interface", `{"type":"markdown","text":"chess.board.text","bind":{"verb":["memo","put"]}}`, true},
		{"a binding reads a verb open to a plugin kind named like the app", `{"type":"markdown","text":"chess.board.text","bind":{"verb":["notes","find"]}}`, true},
		{"a binding reads a verb open to a list of kinds holding a star", `{"type":"markdown","text":"chess.board.text","bind":{"verb":["notes","probe"]}}`, true},
		{"a binding reads a native verb open to no interface", `{"type":"markdown","text":"chess.board.text","bind":{"verb":["memory","list"]}}`, true},
		{"a binding reads a read verb open to every interface", `{"type":"markdown","text":"chess.board.text","bind":{"verb":["session","list"]}}`, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			apps := newTestAppsAmong(t, leaves, drawingPlugin(t, "album", func(*contracts.UIDeclaration) {}))
			err := create(caller("alex"), apps, "chess", chessApp(tc.block))
			if tc.refused && !errors.Is(err, ErrAppInvalid) {
				t.Fatalf("set = %v, want %v", err, ErrAppInvalid)
			}
			if !tc.refused && err != nil {
				t.Fatalf("set = %v, want nil", err)
			}
		})
	}
}

func TestACallerSeesItsAppsAfterThePluginsAndASessionDoesNot(t *testing.T) {
	log := slog.New(slog.DiscardHandler)
	plugins := installed(nil, drawingPlugin(t, "album", func(*contracts.UIDeclaration) {}))
	anyoneIsAlex := func(context.Context) string { return "alex" }
	apps := NewApps(t.TempDir(), anyoneIsAlex, plugins, log)
	interfaces := NewInterfaces(plugins, apps, log)
	if err := create(caller("alex"), apps, "chess", chessApp(textBlock)); err != nil {
		t.Fatalf("set = %v", err)
	}
	for name, tc := range map[string]struct {
		principal authz.Principal
		want      []string
	}{
		"a person":              {authz.Principal{ID: "chat:alex"}, []string{"album", "chess"}},
		"a session of a person": {authz.SessionPrincipal("revue"), []string{"album"}},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := authz.WithPrincipal(t.Context(), tc.principal)
			if got := contributedKinds(interfaces.Contributions(ctx)); !slices.Equal(got, tc.want) {
				t.Fatalf("contributions = %v, want %v", got, tc.want)
			}
			if got := translatedKinds(interfaces.Catalog(ctx, i18n.English)); !slices.Equal(got, tc.want) {
				t.Fatalf("catalog = %v, want %v", got, tc.want)
			}
		})
	}
}

func contributedKinds(contributions protocol.UIContributions) []string {
	kinds := make([]string, 0, len(contributions))
	for index := range contributions {
		kinds = append(kinds, contributions[index].Kind)
	}
	return kinds
}

func translatedKinds(catalog protocol.UICatalog) []string {
	kinds := make([]string, 0, len(catalog))
	for index := range catalog {
		kinds = append(kinds, catalog[index].Kind)
	}
	return kinds
}
