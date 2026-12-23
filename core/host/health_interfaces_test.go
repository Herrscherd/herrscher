package host

import (
	"context"
	"log/slog"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/health"
)

func TestARejectedInterfaceReachesTheHealthReportWithItsReason(t *testing.T) {
	for name, tc := range rejectedInterfaceCases(t) {
		t.Run(name, func(t *testing.T) {
			check := rejectedInterfaceCheck(t, tc.cmds, tc.plugin)
			if check.Group != health.GroupInterfaces || check.Name != "album" || check.Report.State != contracts.HealthDegraded {
				t.Fatalf("check = %+v, want a degraded interfaces check named album", check)
			}
			if check.Report.Detail.Code != tc.want {
				t.Fatalf("detail = %+v, want code %v", check.Report.Detail, tc.want)
			}
			view, err := health.Snapshot{Checks: []health.Check{check}}.View(clitext.NewMessages(), i18n.English)
			if err != nil {
				t.Fatalf("View: %v", err)
			}
			if len(view.Sections) != 1 || view.Sections[0].Group != health.GroupInterfaces {
				t.Fatalf("view = %+v, want an interfaces section", view.Sections)
			}
		})
	}
}

type rejectedInterfaceCase struct {
	cmds   []contracts.Cmd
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
			cmds:   mountedCmds(t, contracts.Leaf(mustName(t, "usage"), contracts.EffectRead, uiNoop).Role(contracts.RoleViewer)),
			plugin: uiBinding(t, "album", "usage"),
			want:   contracts.CodeHealthInterfaceVerb,
		},
	}
}

func mountedCmds(t *testing.T, nodes ...contracts.TreeNode) []contracts.Cmd {
	t.Helper()
	reg := cli.NewRegistry(clitext.NewMessages())
	for _, node := range nodes {
		if err := reg.Mount(contracts.Native(), node); err != nil {
			t.Fatal(err)
		}
	}
	return reg.Commands()
}

func rejectedInterfaceCheck(t *testing.T, cmds []contracts.Cmd, plugin contracts.Plugin) health.Check {
	t.Helper()
	_, rejected := uiServedBy(cmds, verbOwners{}, []contracts.Plugin{plugin}, slog.New(slog.DiscardHandler))
	inputs := healthInputs{now: time.Now, interfaces: func() []uiRejection { return rejected }}
	checks, _ := health.Runner{Now: time.Now}.Run(context.Background(), uiInterfaceProbes(inputs), false)
	if len(checks) != 1 {
		t.Fatalf("checks = %+v, want the one rejected interface", checks)
	}
	return checks[0]
}

func TestAnInterfaceThatIsServedLeavesNoHealthCheck(t *testing.T) {
	_, rejected := uiServedBy(nil, verbOwners{}, []contracts.Plugin{uiTestPlugin(t, "album", func(*contracts.UIDeclaration) {})}, slog.New(slog.DiscardHandler))
	if len(rejected) != 0 {
		t.Fatalf("rejected = %+v, want none", rejected)
	}
	inputs := healthInputs{now: time.Now, interfaces: func() []uiRejection { return rejected }}
	if probes := uiInterfaceProbes(inputs); len(probes) != 0 {
		t.Fatalf("probes = %d, want none", len(probes))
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
