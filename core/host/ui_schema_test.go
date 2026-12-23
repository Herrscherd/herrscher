package host

import (
	"context"
	"log/slog"
	"testing"
	"testing/fstest"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/internal/schematest"
)

func TestUIContributionsOutputMatchesTheSchema(t *testing.T) {
	cmds := mountedCmds(t, contracts.Family(mustName(t, "album"), contracts.RoleOperator, contracts.Leaf(mustName(t, "count"), contracts.EffectRead, uiNoop)))
	plugins := []contracts.Plugin{uiAction(t, "album", "album", "count")}
	served := uiServedFor(cmds, []string{"album count"}, plugins)
	run := uiContributionsRun(func() []uiServed { return served }, func(context.Context) []uiServed { return nil })
	text, err := cli.Plain(run(t.Context(), contracts.Input{}))
	if err != nil {
		t.Fatal(err)
	}
	schematest.Validate(t, "UIContributions", []byte(text))
}

func TestUICatalogOutputMatchesTheSchema(t *testing.T) {
	plugin := uiCatalogPlugin(t, "album", fstest.MapFS{
		"en.json": {Data: []byte(`[{"id":"album.label","other":"Albums"},{"id":"album.count","zero":"no album","one":"{{.Count}} album","other":"{{.Count}} albums"}]`)},
		"fr.json": {Data: []byte(`[{"id":"album.label","other":"Albums fr"}]`)},
	})
	served := uiServedFor(nil, nil, []contracts.Plugin{plugin})
	run := uiCatalogRun(func() []uiServed { return served }, func(context.Context) []uiServed { return nil }, func() i18n.Language { return i18n.French }, slog.New(slog.DiscardHandler))
	text, err := cli.Plain(run(t.Context(), contracts.Input{}))
	if err != nil {
		t.Fatal(err)
	}
	schematest.Validate(t, "UICatalog", []byte(text))
}
