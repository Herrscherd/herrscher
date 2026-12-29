package ui

import (
	"bytes"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher-contracts/protocol"
	"github.com/Herrscherd/herrscher-contracts/ui"
)

func TestCatalogAnswersInTheLanguageAsked(t *testing.T) {
	declared := albumWithCatalog(t, fstest.MapFS{
		"en.json": {Data: []byte(`[{"id":"album.label","other":"Albums"}]`)},
		"fr.json": {Data: []byte(`[{"id":"album.label","other":"Albums fr"}]`)},
	})
	got := catalogOf(drawnAmong(nil, nil, []plugin.Plugin{declared}), i18n.French, slog.New(slog.DiscardHandler))
	if len(got) != 1 || got[0].Language != "fr" || got[0].Messages["album.label"].Other != "Albums fr" {
		t.Fatalf("ui catalog = %+v, want the French text of album.label", got)
	}
}

func TestCatalogFallsBackToEnglishForAKeyAbsentInTheLanguageAsked(t *testing.T) {
	declared := albumWithCatalog(t, fstest.MapFS{
		"en.json": {Data: []byte(`[{"id":"album.label","other":"Albums"},{"id":"album.total","other":"{{.Count}} albums"}]`)},
		"fr.json": {Data: []byte(`[{"id":"album.label","other":"Albums fr"}]`)},
	})
	got := catalogOf(drawnAmong(nil, nil, []plugin.Plugin{declared}), i18n.French, slog.New(slog.DiscardHandler))
	if len(got) != 1 || got[0].Messages["album.total"].Other != "{{.Count}} albums" {
		t.Fatalf("ui catalog = %+v, want album.total in English, the French catalog lacks it", got)
	}
}

func TestCatalogCarriesEachPluralFormOfAMessage(t *testing.T) {
	declared := albumWithCatalog(t, fstest.MapFS{
		"en.json": {Data: []byte(`[{"id":"album.count","zero":"no album","one":"{{.Count}} album","other":"{{.Count}} albums"}]`)},
	})
	got := catalogOf(drawnAmong(nil, nil, []plugin.Plugin{declared}), i18n.English, slog.New(slog.DiscardHandler))
	want := protocol.UIMessage{Zero: "no album", One: "{{.Count}} album", Other: "{{.Count}} albums"}
	if len(got) != 1 || got[0].Messages["album.count"] != want {
		t.Fatalf("ui catalog = %s, want the zero, one and other forms of album.count", summaryOf(got))
	}
}

func TestCatalogNamesEnglishWhenTheLanguageAskedHasNoFile(t *testing.T) {
	declared := albumWithCatalog(t, fstest.MapFS{"en.json": {Data: []byte(`[{"id":"album.label","other":"Albums"}]`)}})
	got := catalogOf(drawnAmong(nil, nil, []plugin.Plugin{declared}), i18n.French, slog.New(slog.DiscardHandler))
	if len(got) != 1 || got[0].Language != i18n.English.String() {
		t.Fatalf("ui catalog = %s, want the bundle named English when French has no file", summaryOf(got))
	}
}

func TestCatalogNamesTheRequestedLanguageWhenItsFileIsPartial(t *testing.T) {
	declared := albumWithCatalog(t, fstest.MapFS{
		"en.json": {Data: []byte(`[{"id":"album.label","other":"Albums"},{"id":"album.count","other":"Count"}]`)},
		"fr.json": {Data: []byte(`[{"id":"album.label","other":"Albums FR"}]`)},
	})
	got := catalogOf(drawnAmong(nil, nil, []plugin.Plugin{declared}), i18n.French, slog.New(slog.DiscardHandler))
	if len(got) != 1 || got[0].Language != i18n.French.String() {
		t.Fatalf("ui catalog = %s, want the bundle named French when its file is partial", summaryOf(got))
	}
}

func TestCatalogServesEnglishWhenTheRequestedFileHasAMessageWithoutOther(t *testing.T) {
	declared := albumWithCatalog(t, fstest.MapFS{
		"en.json": {Data: []byte(`[{"id":"album.label","other":"Albums"}]`)},
		"fr.json": {Data: []byte(`[{"id":"album.label","other":"Albums FR"},{"id":"album.broken","one":"un album"}]`)},
	})
	var logs bytes.Buffer
	got := catalogOf(drawnAmong(nil, nil, []plugin.Plugin{declared}), i18n.French, slog.New(slog.NewTextHandler(&logs, nil)))
	if len(got) != 1 || got[0].Language != i18n.English.String() || got[0].Messages["album.label"].Other != "Albums" {
		t.Fatalf("ui catalog = %s, want the English catalog of album when the French file has a message without other", summaryOf(got))
	}
	if !strings.Contains(logs.String(), "plugin catalog answered in English") {
		t.Fatalf("log = %q, want a warning that the English catalog was served", logs.String())
	}
}

func TestCatalogLeavesOutAPluginWhoseRequestedFileDoesNotParse(t *testing.T) {
	declared := albumWithCatalog(t, fstest.MapFS{
		"en.json": {Data: []byte(`[{"id":"album.label","other":"Albums"}]`)},
		"fr.json": {Data: []byte(`[{"id":"album.label","other":`)},
	})
	served := []drawn{{plugin: &declared, bundle: ui.Bundle{Kind: "album"}}}
	var logs bytes.Buffer
	got := catalogOf(served, i18n.French, slog.New(slog.NewTextHandler(&logs, nil)))
	if len(got) != 0 {
		t.Fatalf("ui catalog = %s, want the plugin left out when its French file does not parse", summaryOf(got))
	}
	if !strings.Contains(logs.String(), "left out") {
		t.Fatalf("log = %q, want a warning that the plugin is left out", logs.String())
	}
	if strings.Contains(logs.String(), "answered in English") {
		t.Fatalf("log = %q, want no English fallback for a file that does not parse", logs.String())
	}
}

func TestCatalogLeavesOutAPluginWhoseEnglishFileIsBroken(t *testing.T) {
	declared := albumWithCatalog(t, fstest.MapFS{
		"en.json": {Data: []byte(`[{"id":"album.label","other":"Albums"},{"id":"album.broken","one":"an album"}]`)},
		"fr.json": {Data: []byte(`[{"id":"album.label","other":"Albums FR"}]`)},
	})
	var logs bytes.Buffer
	served, rejected := checkInterfaces(nil, []plugin.Plugin{declared}, slog.New(slog.NewTextHandler(&logs, nil)))
	if len(served) != 0 || len(rejected) != 1 {
		t.Fatalf("served = %s, rejected = %+v, want the plugin left out when its English file is broken", summaryOf(catalogOf(served, i18n.French, slog.New(slog.DiscardHandler))), rejected)
	}
	if !strings.Contains(logs.String(), "plugin interface left out") {
		t.Fatalf("log = %q, want a warning for the plugin left out", logs.String())
	}
}

func TestCatalogLeavesOutAnInterfaceTheHostRefused(t *testing.T) {
	leaves := leavesOf(t, command.Family(mustName(t, "album"), contracts.RoleOperator, command.Leaf(mustName(t, "count"), contracts.EffectRead, noop)))
	plugins := []plugin.Plugin{
		albumWithCatalog(t, fstest.MapFS{"en.json": {Data: []byte(`[{"id":"album.label","other":"Albums"}]`)}}),
		reading(t, "thief", "album", "count"),
	}
	got := catalogOf(drawnAmong(leaves, []string{"album count"}, plugins), i18n.English, slog.New(slog.DiscardHandler))
	if len(got) != 1 || got[0].Kind != "album" {
		t.Fatalf("ui catalog = %s, want only album: thief's interface is refused", summaryOf(got))
	}
}

func TestCatalogIsAnEmptyArrayWithoutAPlugin(t *testing.T) {
	got := catalogOf(drawnAmong(nil, nil, nil), i18n.English, slog.New(slog.DiscardHandler))
	if got == nil || len(got) != 0 {
		t.Fatalf("ui catalog without a plugin holds %d bundles, want an empty array", len(got))
	}
}

func TestCatalogLeavesOutACatalogOverTheLimit(t *testing.T) {
	oversized := `[{"id":"album.label","other":"` + strings.Repeat("a", catalogMaxBytes) + `"}]`
	declared := albumWithCatalog(t, fstest.MapFS{"en.json": {Data: []byte(oversized)}})
	var logs bytes.Buffer
	served, rejected := checkInterfaces(nil, []plugin.Plugin{declared}, slog.New(slog.NewTextHandler(&logs, nil)))
	if len(served) != 0 || len(rejected) != 1 {
		t.Fatalf("served = %d, rejected = %+v, want the oversized catalog left out", len(served), rejected)
	}
	if !strings.Contains(logs.String(), "plugin interface left out") {
		t.Fatalf("log = %q, want a warning for the oversized catalog", logs.String())
	}
}

func TestCatalogIsBuiltOncePerLanguage(t *testing.T) {
	var built []i18n.Language
	catalogs := newCatalogs(func(lang i18n.Language) protocol.UICatalog {
		built = append(built, lang)
		return nil
	})
	for _, lang := range []i18n.Language{i18n.French, i18n.French, i18n.English, i18n.French} {
		catalogs.of(lang)
	}
	if !slices.Equal(built, []i18n.Language{i18n.French, i18n.English}) {
		t.Fatalf("built %v, want French then English, each once", built)
	}
}

func summaryOf(catalog protocol.UICatalog) string {
	parts := make([]string, 0, len(catalog))
	for _, bundle := range catalog {
		parts = append(parts, fmt.Sprintf("%s/%s/%d messages", bundle.Kind, bundle.Language, len(bundle.Messages)))
	}
	return fmt.Sprintf("%d bundles [%s]", len(catalog), strings.Join(parts, ", "))
}
