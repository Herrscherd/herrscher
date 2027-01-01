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
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/connector"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher-contracts/protocol"
	"github.com/Herrscherd/herrscher-contracts/ui"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

func TestContributionsKeepAnInterfaceBoundToItsOwnOrAReadVerbOpenedToIt(t *testing.T) {
	leaves := leavesOf(
		t,
		command.Family(mustName(t, "album"), contracts.RoleOperator, command.Leaf(mustName(t, "count"), contracts.EffectRead, noop)),
		command.Leaf(mustName(t, "health"), contracts.EffectRead, noop).Role(contracts.RoleOperator).Reach(contracts.UIReachAll()),
		command.Family(mustName(t, "memory"), contracts.RoleOperator, command.Leaf(mustName(t, "search"), contracts.EffectRead, noop).Reach(contracts.UIReachAll())),
	)
	plugins := []plugin.Plugin{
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
	leaves := leavesOf(t, command.Family(mustName(t, "album"), contracts.RoleOperator, command.Leaf(mustName(t, "count"), contracts.EffectRead, noop)))
	plugins := []plugin.Plugin{
		{Manifest: contracts.Manifest{Kind: "album"}},
		reading(t, "thief", "album", "count"),
	}
	if got := kindsDrawn(leaves, []string{"album count"}, nil, plugins); got != "" {
		t.Fatalf("contributions = %q, want none", got)
	}
}

func TestContributionsLeaveOutAnActionOnANativeVerbOfThePluginsKind(t *testing.T) {
	leaves := leavesOf(t, command.Family(mustName(t, "session"), contracts.RoleOperator, command.Leaf(mustName(t, "new"), contracts.EffectWrite, noop)))
	plugins := []plugin.Plugin{running(t, "session", "session", "new")}
	if got := kindsDrawn(leaves, nil, nil, plugins); got != "" {
		t.Fatalf("contributions = %q, want none: a native verb belongs to no plugin", got)
	}
}

func TestContributionsFollowTheReachOfANativeVerb(t *testing.T) {
	cases := map[string]struct {
		leaves []command.Facts
		plugin plugin.Plugin
		want   string
	}{
		"read opened to all":                     {leavesOf(t, command.Leaf(mustName(t, "health"), contracts.EffectRead, noop).Role(contracts.RoleOperator).Reach(contracts.UIReachAll())), reading(t, "native", "health"), "native"},
		"read not opened":                        {leavesOf(t, command.Leaf(mustName(t, "health"), contracts.EffectRead, noop).Role(contracts.RoleOperator)), reading(t, "native", "health"), ""},
		"read opened to another plugin":          {leavesOf(t, command.Leaf(mustName(t, "health"), contracts.EffectRead, noop).Role(contracts.RoleOperator).Reach(contracts.UIReachPlugins("other"))), reading(t, "native", "health"), ""},
		"read opened to the plugin by name":      {leavesOf(t, command.Leaf(mustName(t, "health"), contracts.EffectRead, noop).Role(contracts.RoleOperator).Reach(contracts.UIReachPlugins("native"))), reading(t, "native", "health"), "native"},
		"read opened to nobody":                  {leavesOf(t, command.Leaf(mustName(t, "health"), contracts.EffectRead, noop).Role(contracts.RoleOperator).Reach(contracts.UIReachNone())), reading(t, "native", "health"), ""},
		"write opened to all, read by a binding": {leavesOf(t, command.Leaf(mustName(t, "health"), contracts.EffectWrite, noop).Role(contracts.RoleOperator).Reach(contracts.UIReachAll())), reading(t, "native", "health"), ""},
		"write opened to all, run by an action":  {leavesOf(t, command.Leaf(mustName(t, "health"), contracts.EffectWrite, noop).Role(contracts.RoleOperator).Reach(contracts.UIReachAll())), running(t, "native", "health"), "native"},
		"write not opened, run by an action":     {leavesOf(t, command.Leaf(mustName(t, "health"), contracts.EffectWrite, noop).Role(contracts.RoleOperator)), running(t, "native", "health"), ""},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if got := kindsDrawn(tc.leaves, nil, nil, []plugin.Plugin{tc.plugin}); got != tc.want {
				t.Fatalf("contributions = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestContributionsKeepAnActionOnTheConnectorOfThePlugin(t *testing.T) {
	leaves := leavesOf(t, command.Family(mustName(t, "gdrive"), contracts.RoleOperator, command.Leaf(mustName(t, "connect"), contracts.EffectWrite, noop)))
	declared := running(t, "drive", "gdrive", "connect")
	declared.Connector = connector.New[struct{}]("gdrive", nil, nil)
	if got := kindsDrawn(leaves, nil, []string{"gdrive"}, []plugin.Plugin{declared}); got != "drive" {
		t.Fatalf("contributions = %q, want drive", got)
	}
}

func TestContributionsLeaveOutAnActionOnTheFamilyOfAConnectorTheDaemonRefused(t *testing.T) {
	leaves := leavesOf(t, command.Family(mustName(t, "session"), contracts.RoleOperator, command.Leaf(mustName(t, "new"), contracts.EffectWrite, noop)))
	declared := running(t, "drive", "session", "new")
	declared.Connector = connector.New[struct{}]("session", nil, nil)
	if got := kindsDrawn(leaves, nil, nil, []plugin.Plugin{declared}); got != "" {
		t.Fatalf("contributions = %q, want none: a refused connector owns no verb", got)
	}
}

func TestARejectedInterfaceIsToldWithItsReason(t *testing.T) {
	for name, tc := range rejectedInterfaceCases(t) {
		t.Run(name, func(t *testing.T) {
			plugins := []plugin.Plugin{tc.plugin}
			_, rejected := checkInterfaces(verbsOf(tc.leaves, nil, plugins), plugins, slog.New(slog.DiscardHandler))
			want := Rejected{Kind: "album", Code: tc.want}
			if len(rejected) != 1 || rejected[0] != want {
				t.Fatalf("rejected = %+v, want %+v", rejected, want)
			}
		})
	}
}

type rejectedInterfaceCase struct {
	leaves []command.Facts
	plugin plugin.Plugin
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
			plugin: albumWithCatalog(t, fstest.MapFS{"en.json": {Data: []byte("not json")}}),
			want:   contracts.CodeHealthInterfaceCatalog,
		},
		"catalog too large": {
			plugin: albumWithCatalog(t, fstest.MapFS{"en.json": {Data: []byte(strings.Repeat(" ", catalogMaxBytes+1))}}),
			want:   contracts.CodeHealthInterfaceCatalog,
		},
		"verb not declared": {
			plugin: reading(t, "album", "album", "missing"),
			want:   contracts.CodeHealthInterfaceVerb,
		},
		"native verb out of reach": {
			leaves: leavesOf(t, command.Leaf(mustName(t, "usage"), contracts.EffectRead, noop).Role(contracts.RoleViewer)),
			plugin: reading(t, "album", "usage"),
			want:   contracts.CodeHealthInterfaceVerb,
		},
	}
}

func TestAServedInterfaceIsNotRejected(t *testing.T) {
	_, rejected := checkInterfaces(nil, []plugin.Plugin{drawingPlugin(t, "album", func(*ui.Declaration) {})}, slog.New(slog.DiscardHandler))
	if len(rejected) != 0 {
		t.Fatalf("rejected = %+v, want none", rejected)
	}
}

func pluginDeclaring(t *testing.T, kind string, declaration []byte) plugin.Plugin {
	t.Helper()
	declared := drawingPlugin(t, kind, func(*ui.Declaration) {})
	declared.UI = fstest.MapFS{ui.DeclarationFile: {Data: declaration}}
	return declared
}

func pluginWithWidgetText(t *testing.T, kind string, catalog []byte) plugin.Plugin {
	t.Helper()
	declared := drawingPlugin(t, kind, func(declaration *ui.Declaration) {
		declaration.Widgets = []ui.Widget{{ID: kind + ".count", Title: kind + ".label", Root: ui.Block{Type: ui.BlockStat}}}
	})
	declared.Catalog = fstest.MapFS{"en.json": {Data: catalog}}
	return declared
}

func TestAppsBindOnlyToReadsOpenToEveryInterface(t *testing.T) {
	leaves := leavesOf(
		t,
		command.Family(mustName(t, "album"), contracts.RoleOperator, command.Leaf(mustName(t, "count"), contracts.EffectRead, noop)),
		command.Family(mustName(t, "ui"), contracts.RoleOperator, command.Group(mustName(t, "prefs"), command.Leaf(mustName(t, "set"), contracts.EffectWrite, noop))),
		command.Family(mustName(t, "session"), contracts.RoleOperator, command.Leaf(mustName(t, "list"), contracts.EffectRead, noop).Reach(contracts.UIReachAll())),
		command.Family(mustName(t, "memory"), contracts.RoleOperator, command.Leaf(mustName(t, "list"), contracts.EffectRead, noop)),
		command.Family(mustName(t, "memo"), contracts.RoleOperator, command.Leaf(mustName(t, "put"), contracts.EffectWrite, noop).Reach(contracts.UIReachAll())),
		command.Family(
			mustName(t, "notes"), contracts.RoleOperator,
			command.Leaf(mustName(t, "find"), contracts.EffectRead, noop).Reach(contracts.UIReachPlugins("chess")),
			command.Leaf(mustName(t, "probe"), contracts.EffectRead, noop).Reach(contracts.UIReachPlugins("*", "chess")),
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
			apps := newTestAppsAmong(t, leaves, drawingPlugin(t, "album", func(*ui.Declaration) {}))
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
	plugins := installed(nil, drawingPlugin(t, "album", func(*ui.Declaration) {}))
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
