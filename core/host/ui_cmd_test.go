package host

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/organisation"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/protocol"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func uiTestProfiles(t *testing.T) *uiProfiles {
	t.Helper()
	dir := t.TempDir()
	store, err := state.LoadState(dir + "/state.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, person := range []string{"alex", "sam"} {
		if err := store.AddPerson(organisation.Person{ID: person, Identities: []string{"chat:" + person}}); err != nil {
			t.Fatal(err)
		}
	}
	return newUIProfiles(filepath.Join(dir, uiProfilesDir), store)
}

func uiProfileOf(ctx context.Context, t *testing.T, profiles *uiProfiles) string {
	t.Helper()
	text, err := plain(profiles.get(ctx, contracts.Input{}))
	if err != nil {
		t.Fatalf("get = %v", err)
	}
	return text
}

func TestEachPersonKeepsTheirOwnInterfaceProfile(t *testing.T) {
	profiles := uiTestProfiles(t)
	alex := contracts.WithPrincipal(context.Background(), "chat:alex")
	sam := contracts.WithPrincipal(context.Background(), "chat:sam")
	if _, err := profiles.set(alex, contracts.Input{Args: map[string]string{uiProfileParam: `{"theme":"dark"}`}}); err != nil {
		t.Fatalf("set = %v", err)
	}
	if got := uiProfileOf(alex, t, profiles); got != `{"theme":"dark"}` {
		t.Fatalf("alex reads %q, want the profile alex saved", got)
	}
	if got := uiProfileOf(sam, t, profiles); got != "" {
		t.Fatalf("sam reads %q, want no profile", got)
	}
	if _, err := profiles.reset(alex, contracts.Input{}); err != nil {
		t.Fatalf("reset = %v", err)
	}
	if got := uiProfileOf(alex, t, profiles); got != "" {
		t.Fatalf("alex reads %q after reset, want no profile", got)
	}
	if _, err := profiles.reset(alex, contracts.Input{}); err != nil {
		t.Fatalf("a second reset = %v, want nil", err)
	}
}

func TestTheLocalSocketKeepsTheProfileOfTheLocalPerson(t *testing.T) {
	profiles := uiTestProfiles(t)
	if _, err := profiles.set(WithLocalOperator(context.Background()), contracts.Input{Args: map[string]string{uiProfileParam: `[1]`}}); err != nil {
		t.Fatalf("set = %v", err)
	}
	if got := uiPersonOf(profiles.store, authz.Principal{ID: authz.LocalPrincipal}); got != state.LocalPersonID {
		t.Fatalf("the local socket is %q, want %q", got, state.LocalPersonID)
	}
	if got := uiProfileOf(WithLocalOperator(context.Background()), t, profiles); got != `[1]` {
		t.Fatalf("the local socket reads %q, want its profile", got)
	}
}

func TestInterfaceProfilesRefuseWhatTheyCannotKeep(t *testing.T) {
	profiles := uiTestProfiles(t)
	cases := []struct {
		name    string
		caller  string
		profile string
		want    error
	}{
		{"caller linked to no person", "chat:nobody", `{}`, errUIProfileNoPerson},
		{"not JSON", "chat:alex", `{theme`, errUIProfileNotJSON},
		{"too large", "chat:alex", `"` + strings.Repeat("a", uiProfileMaxBytes) + `"`, errUIProfileTooLarge},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := contracts.WithPrincipal(context.Background(), tc.caller)
			if _, err := profiles.set(ctx, contracts.Input{Args: map[string]string{uiProfileParam: tc.profile}}); !errors.Is(err, tc.want) {
				t.Fatalf("set = %v, want %v", err, tc.want)
			}
		})
	}
	if _, err := profiles.get(contracts.WithPrincipal(context.Background(), "chat:nobody"), contracts.Input{}); !errors.Is(err, errUIProfileNoPerson) {
		t.Fatalf("get by an unlinked caller = %v, want %v", err, errUIProfileNoPerson)
	}
}

func uiTestPlugin(t *testing.T, kind string, change func(*contracts.UIDeclaration)) contracts.Plugin {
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

func uiBinding(t *testing.T, kind string, verb ...string) contracts.Plugin {
	t.Helper()
	return uiTestPlugin(t, kind, func(declaration *contracts.UIDeclaration) {
		declaration.Widgets = []contracts.UIWidget{{
			ID: kind + ".count", Title: kind + ".label",
			Root: contracts.UIBlock{Type: contracts.BlockStat, Bind: &contracts.UIBinding{Verb: verb}},
		}}
	})
}

func uiAction(t *testing.T, kind string, verb ...string) contracts.Plugin {
	t.Helper()
	return uiTestPlugin(t, kind, func(declaration *contracts.UIDeclaration) {
		declaration.Palette = []contracts.UIAction{{ID: kind + ".run", Label: kind + ".label", Run: verb}}
	})
}

func contributedAmong(leaves []contracts.Facts, contributed []string) []contracts.Facts {
	marked := slices.Clone(leaves)
	for index := range marked {
		marked[index].Contributed = slices.Contains(contributed, spacedPath(marked[index].Path))
	}
	return marked
}

func uiContributionKinds(leaves []contracts.Facts, contributed, hostedConnectors []string, plugins []contracts.Plugin) string {
	verbs := uiVerbs(contributedAmong(leaves, contributed), hostedConnectors, plugins)
	served, _ := uiServedBy(verbs, plugins, slog.New(slog.DiscardHandler))
	got := uiBundlesOf(served)
	kinds := make([]string, 0, len(got))
	for index := range got {
		kinds = append(kinds, got[index].Kind)
	}
	return strings.Join(kinds, ",")
}

func uiNoop(context.Context, contracts.Input) (contracts.Result, error) {
	return contracts.Result{}, nil
}

func TestUIContributionsKeepAnInterfaceBoundToItsOwnOrAReadVerbOpenedToIt(t *testing.T) {
	leaves := leavesOf(
		t,
		contracts.Family(mustName(t, "album"), contracts.RoleOperator, contracts.Leaf(mustName(t, "count"), contracts.EffectRead, uiNoop)),
		contracts.Leaf(mustName(t, "health"), contracts.EffectRead, uiNoop).Role(contracts.RoleOperator).Reach(contracts.UIReachAll()),
		contracts.Family(mustName(t, "memory"), contracts.RoleOperator, contracts.Leaf(mustName(t, "search"), contracts.EffectRead, uiNoop).Reach(contracts.UIReachAll())),
	)
	plugins := []contracts.Plugin{
		uiBinding(t, "album", "album", "count"),
		uiBinding(t, "native", "health"),
		uiBinding(t, "recall", "memory", "search"),
		{Manifest: contracts.Manifest{Kind: "plain"}},
	}
	if got := uiContributionKinds(leaves, []string{"album count", "memory search"}, nil, plugins); got != "album,native,recall" {
		t.Fatalf("contributions = %q, want album, native and recall", got)
	}
}

func TestUIContributionsLeaveOutAnInterfaceBoundToAnotherPluginsVerb(t *testing.T) {
	leaves := leavesOf(t, contracts.Family(mustName(t, "album"), contracts.RoleOperator, contracts.Leaf(mustName(t, "count"), contracts.EffectRead, uiNoop)))
	plugins := []contracts.Plugin{
		{Manifest: contracts.Manifest{Kind: "album"}},
		uiBinding(t, "thief", "album", "count"),
	}
	if got := uiContributionKinds(leaves, []string{"album count"}, nil, plugins); got != "" {
		t.Fatalf("contributions = %q, want none", got)
	}
}

func TestUIContributionsLeaveOutAnActionOnANativeVerbOfThePluginsKind(t *testing.T) {
	leaves := leavesOf(t, contracts.Family(mustName(t, "session"), contracts.RoleOperator, contracts.Leaf(mustName(t, "new"), contracts.EffectWrite, uiNoop)))
	plugins := []contracts.Plugin{uiAction(t, "session", "session", "new")}
	if got := uiContributionKinds(leaves, nil, nil, plugins); got != "" {
		t.Fatalf("contributions = %q, want none: a native verb belongs to no plugin", got)
	}
}

func TestUIContributionsFollowTheReachOfANativeVerb(t *testing.T) {
	cases := map[string]struct {
		leaves []contracts.Facts
		plugin contracts.Plugin
		want   string
	}{
		"read opened to all":                     {leavesOf(t, contracts.Leaf(mustName(t, "health"), contracts.EffectRead, uiNoop).Role(contracts.RoleOperator).Reach(contracts.UIReachAll())), uiBinding(t, "native", "health"), "native"},
		"read not opened":                        {leavesOf(t, contracts.Leaf(mustName(t, "health"), contracts.EffectRead, uiNoop).Role(contracts.RoleOperator)), uiBinding(t, "native", "health"), ""},
		"read opened to another plugin":          {leavesOf(t, contracts.Leaf(mustName(t, "health"), contracts.EffectRead, uiNoop).Role(contracts.RoleOperator).Reach(contracts.UIReachPlugins("other"))), uiBinding(t, "native", "health"), ""},
		"read opened to the plugin by name":      {leavesOf(t, contracts.Leaf(mustName(t, "health"), contracts.EffectRead, uiNoop).Role(contracts.RoleOperator).Reach(contracts.UIReachPlugins("native"))), uiBinding(t, "native", "health"), "native"},
		"read opened to nobody":                  {leavesOf(t, contracts.Leaf(mustName(t, "health"), contracts.EffectRead, uiNoop).Role(contracts.RoleOperator).Reach(contracts.UIReachNone())), uiBinding(t, "native", "health"), ""},
		"write opened to all, read by a binding": {leavesOf(t, contracts.Leaf(mustName(t, "health"), contracts.EffectWrite, uiNoop).Role(contracts.RoleOperator).Reach(contracts.UIReachAll())), uiBinding(t, "native", "health"), ""},
		"write opened to all, run by an action":  {leavesOf(t, contracts.Leaf(mustName(t, "health"), contracts.EffectWrite, uiNoop).Role(contracts.RoleOperator).Reach(contracts.UIReachAll())), uiAction(t, "native", "health"), "native"},
		"write not opened, run by an action":     {leavesOf(t, contracts.Leaf(mustName(t, "health"), contracts.EffectWrite, uiNoop).Role(contracts.RoleOperator)), uiAction(t, "native", "health"), ""},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if got := uiContributionKinds(tc.leaves, nil, nil, []contracts.Plugin{tc.plugin}); got != tc.want {
				t.Fatalf("contributions = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestUIContributionsKeepAnActionOnTheConnectorOfThePlugin(t *testing.T) {
	leaves := leavesOf(t, contracts.Family(mustName(t, "gdrive"), contracts.RoleOperator, contracts.Leaf(mustName(t, "connect"), contracts.EffectWrite, uiNoop)))
	plugin := uiAction(t, "drive", "gdrive", "connect")
	plugin.Connector = contracts.NewConnector[struct{}]("gdrive", nil, nil)
	if got := uiContributionKinds(leaves, nil, []string{"gdrive"}, []contracts.Plugin{plugin}); got != "drive" {
		t.Fatalf("contributions = %q, want drive", got)
	}
}

func TestUIContributionsLeaveOutAnActionOnTheFamilyOfAConnectorTheDaemonRefused(t *testing.T) {
	leaves := leavesOf(t, contracts.Family(mustName(t, "session"), contracts.RoleOperator, contracts.Leaf(mustName(t, "new"), contracts.EffectWrite, uiNoop)))
	plugin := uiAction(t, "drive", "session", "new")
	plugin.Connector = contracts.NewConnector[struct{}]("session", nil, nil)
	if got := uiContributionKinds(leaves, nil, nil, []contracts.Plugin{plugin}); got != "" {
		t.Fatalf("contributions = %q, want none: a refused connector owns no verb", got)
	}
}

func TestTheLocalSocketLinkedToAPersonKeepsThatPersonsProfile(t *testing.T) {
	dir := t.TempDir()
	seeded, err := json.Marshal(&state.State{People: []organisation.Person{{ID: "sam", Identities: []string{"chat:sam", authz.LocalPrincipal}}}})
	if err != nil {
		t.Fatal(err)
	}
	if writeErr := os.WriteFile(filepath.Join(dir, "state.json"), seeded, uiProfileFileMode); writeErr != nil {
		t.Fatal(writeErr)
	}
	store, err := state.LoadState(filepath.Join(dir, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	profiles := newUIProfiles(filepath.Join(dir, uiProfilesDir), store)
	if _, err := profiles.set(WithLocalOperator(context.Background()), contracts.Input{Args: map[string]string{uiProfileParam: `[2]`}}); err != nil {
		t.Fatalf("set = %v", err)
	}
	if got := uiProfileOf(contracts.WithPrincipal(context.Background(), "chat:sam"), t, profiles); got != `[2]` {
		t.Fatalf("sam reads %q, want the profile the local socket saved", got)
	}
}

func TestAnInterfaceProfileIsReadableByTheDaemonUserAlone(t *testing.T) {
	profiles := uiTestProfiles(t)
	alex := contracts.WithPrincipal(context.Background(), "chat:alex")
	if _, err := profiles.set(alex, contracts.Input{Args: map[string]string{uiProfileParam: `{}`}}); err != nil {
		t.Fatalf("set = %v", err)
	}
	path, err := profiles.pathOf(alex)
	if err != nil {
		t.Fatal(err)
	}
	for _, check := range []struct {
		path string
		want fs.FileMode
	}{{profiles.dir, 0o700}, {path, 0o600}} {
		info, err := os.Stat(check.path)
		if err != nil {
			t.Fatal(err)
		}
		if got := info.Mode().Perm(); got != check.want {
			t.Fatalf("%s mode = %o, want %o", check.path, got, check.want)
		}
	}
}

func TestInterfaceProfilesSweepTheStagingFilesAWriteLeftBehind(t *testing.T) {
	dir := t.TempDir()
	staging := filepath.Join(dir, ".616c6578.json.123456")
	if err := os.WriteFile(staging, []byte("{"), uiProfileFileMode); err != nil {
		t.Fatal(err)
	}
	abandoned := time.Now().Add(-time.Hour)
	if err := os.Chtimes(staging, abandoned, abandoned); err != nil {
		t.Fatal(err)
	}
	newUIProfiles(dir, nil)
	if _, err := os.Stat(staging); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("staging file still there: %v", err)
	}
}

func TestUIContributionsSeeTheConnectorsTheDaemonHosts(t *testing.T) {
	hosted := connectorstest.New(t, "alpha").Connector()
	reg, _, err := buildRegistryWithConnectors(t, io.Discard, []*contracts.Connector{hosted}, nil, nil)
	if err != nil {
		t.Fatalf("the host did not start: %v", err)
	}
	var connectorVerb []string
	leaves := reg.Index().Leaves()
	for index := range leaves {
		leaf := &leaves[index]
		if leaf.Path[0] == "alpha" {
			connectorVerb = leaf.Path
			break
		}
	}
	if connectorVerb == nil {
		t.Fatal("the hosted connector alpha registered no verb")
	}
	plugin := uiAction(t, "album", connectorVerb...)
	plugin.Connector = hosted
	contracts.Default.Register(plugin)
	out, err := dispatchText(t.Context(), reg, []string{"ui", "contributions"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `"album"`) {
		t.Fatalf("ui contributions = %s, want the interface of album, whose connector the daemon hosts", out)
	}
}

func uiCatalogPlugin(t *testing.T, kind string, catalogs fstest.MapFS) contracts.Plugin {
	t.Helper()
	plugin := uiTestPlugin(t, kind, func(*contracts.UIDeclaration) {})
	plugin.Catalog = catalogs
	return plugin
}

func uiServedFor(leaves []contracts.Facts, contributed []string, plugins []contracts.Plugin) []uiServed {
	served, _ := uiServedBy(uiVerbs(contributedAmong(leaves, contributed), nil, plugins), plugins, slog.New(slog.DiscardHandler))
	return served
}

func TestUICatalogAnswersInTheLanguageAsked(t *testing.T) {
	plugin := uiCatalogPlugin(t, "album", fstest.MapFS{
		"en.json": {Data: []byte(`[{"id":"album.label","other":"Albums"}]`)},
		"fr.json": {Data: []byte(`[{"id":"album.label","other":"Albums fr"}]`)},
	})
	got := uiCatalogOf(uiServedFor(nil, nil, []contracts.Plugin{plugin}), i18n.French, slog.New(slog.DiscardHandler))
	if len(got) != 1 || got[0].Language != "fr" || got[0].Messages["album.label"].Other != "Albums fr" {
		t.Fatalf("ui catalog = %+v, want the French text of album.label", got)
	}
}

func TestUICatalogFallsBackToEnglishForAKeyAbsentInTheLanguageAsked(t *testing.T) {
	plugin := uiCatalogPlugin(t, "album", fstest.MapFS{
		"en.json": {Data: []byte(`[{"id":"album.label","other":"Albums"},{"id":"album.total","other":"{{.Count}} albums"}]`)},
		"fr.json": {Data: []byte(`[{"id":"album.label","other":"Albums fr"}]`)},
	})
	got := uiCatalogOf(uiServedFor(nil, nil, []contracts.Plugin{plugin}), i18n.French, slog.New(slog.DiscardHandler))
	if len(got) != 1 || got[0].Messages["album.total"].Other != "{{.Count}} albums" {
		t.Fatalf("ui catalog = %+v, want album.total in English, the French catalog lacks it", got)
	}
}

func TestUICatalogCarriesEachPluralFormOfAMessage(t *testing.T) {
	plugin := uiCatalogPlugin(t, "album", fstest.MapFS{
		"en.json": {Data: []byte(`[{"id":"album.count","zero":"no album","one":"{{.Count}} album","other":"{{.Count}} albums"}]`)},
	})
	got := uiCatalogOf(uiServedFor(nil, nil, []contracts.Plugin{plugin}), i18n.English, slog.New(slog.DiscardHandler))
	want := protocol.UIMessage{Zero: "no album", One: "{{.Count}} album", Other: "{{.Count}} albums"}
	if len(got) != 1 || got[0].Messages["album.count"] != want {
		t.Fatalf("ui catalog = %s, want the zero, one and other forms of album.count", catalogSummary(got))
	}
}

func TestUICatalogNamesEnglishWhenTheLanguageAskedHasNoFile(t *testing.T) {
	plugin := uiCatalogPlugin(t, "album", fstest.MapFS{"en.json": {Data: []byte(`[{"id":"album.label","other":"Albums"}]`)}})
	got := uiCatalogOf(uiServedFor(nil, nil, []contracts.Plugin{plugin}), i18n.French, slog.New(slog.DiscardHandler))
	if len(got) != 1 || got[0].Language != i18n.English.String() {
		t.Fatalf("ui catalog = %s, want the bundle named English when French has no file", catalogSummary(got))
	}
}

func TestUICatalogNamesTheRequestedLanguageWhenItsFileIsPartial(t *testing.T) {
	plugin := uiCatalogPlugin(t, "album", fstest.MapFS{
		"en.json": {Data: []byte(`[{"id":"album.label","other":"Albums"},{"id":"album.count","other":"Count"}]`)},
		"fr.json": {Data: []byte(`[{"id":"album.label","other":"Albums FR"}]`)},
	})
	got := uiCatalogOf(uiServedFor(nil, nil, []contracts.Plugin{plugin}), i18n.French, slog.New(slog.DiscardHandler))
	if len(got) != 1 || got[0].Language != i18n.French.String() {
		t.Fatalf("ui catalog = %s, want the bundle named French when its file is partial", catalogSummary(got))
	}
}

func TestUICatalogServesEnglishWhenTheRequestedFileHasAMessageWithoutOther(t *testing.T) {
	plugin := uiCatalogPlugin(t, "album", fstest.MapFS{
		"en.json": {Data: []byte(`[{"id":"album.label","other":"Albums"}]`)},
		"fr.json": {Data: []byte(`[{"id":"album.label","other":"Albums FR"},{"id":"album.broken","one":"un album"}]`)},
	})
	var logs bytes.Buffer
	got := uiCatalogOf(uiServedFor(nil, nil, []contracts.Plugin{plugin}), i18n.French, slog.New(slog.NewTextHandler(&logs, nil)))
	if len(got) != 1 || got[0].Language != i18n.English.String() || got[0].Messages["album.label"].Other != "Albums" {
		t.Fatalf("ui catalog = %s, want the English catalog of album when the French file has a message without other", catalogSummary(got))
	}
	if !strings.Contains(logs.String(), "plugin catalog answered in English") {
		t.Fatalf("log = %q, want a warning that the English catalog was served", logs.String())
	}
}

func TestUICatalogLeavesOutAPluginWhoseRequestedFileDoesNotParse(t *testing.T) {
	plugin := uiCatalogPlugin(t, "album", fstest.MapFS{
		"en.json": {Data: []byte(`[{"id":"album.label","other":"Albums"}]`)},
		"fr.json": {Data: []byte(`[{"id":"album.label","other":`)},
	})
	served := []uiServed{{plugin: &plugin, bundle: contracts.UIBundle{Kind: "album"}}}
	var logs bytes.Buffer
	got := uiCatalogOf(served, i18n.French, slog.New(slog.NewTextHandler(&logs, nil)))
	if len(got) != 0 {
		t.Fatalf("ui catalog = %s, want the plugin left out when its French file does not parse", catalogSummary(got))
	}
	if !strings.Contains(logs.String(), "left out") {
		t.Fatalf("log = %q, want a warning that the plugin is left out", logs.String())
	}
	if strings.Contains(logs.String(), "answered in English") {
		t.Fatalf("log = %q, want no English fallback for a file that does not parse", logs.String())
	}
}

func TestUICatalogLeavesOutAPluginWhoseEnglishFileIsBroken(t *testing.T) {
	plugin := uiCatalogPlugin(t, "album", fstest.MapFS{
		"en.json": {Data: []byte(`[{"id":"album.label","other":"Albums"},{"id":"album.broken","one":"an album"}]`)},
		"fr.json": {Data: []byte(`[{"id":"album.label","other":"Albums FR"}]`)},
	})
	var logs bytes.Buffer
	served, rejected := uiServedBy(nil, []contracts.Plugin{plugin}, slog.New(slog.NewTextHandler(&logs, nil)))
	if len(served) != 0 || len(rejected) != 1 {
		t.Fatalf("served = %s, rejected = %+v, want the plugin left out when its English file is broken", catalogSummary(uiCatalogOf(served, i18n.French, slog.New(slog.DiscardHandler))), rejected)
	}
	if !strings.Contains(logs.String(), "plugin interface left out") {
		t.Fatalf("log = %q, want a warning for the plugin left out", logs.String())
	}
}

func TestUICatalogLeavesOutAnInterfaceTheHostRefused(t *testing.T) {
	leaves := leavesOf(t, contracts.Family(mustName(t, "album"), contracts.RoleOperator, contracts.Leaf(mustName(t, "count"), contracts.EffectRead, uiNoop)))
	plugins := []contracts.Plugin{
		uiCatalogPlugin(t, "album", fstest.MapFS{"en.json": {Data: []byte(`[{"id":"album.label","other":"Albums"}]`)}}),
		uiBinding(t, "thief", "album", "count"),
	}
	got := uiCatalogOf(uiServedFor(leaves, []string{"album count"}, plugins), i18n.English, slog.New(slog.DiscardHandler))
	if len(got) != 1 || got[0].Kind != "album" {
		t.Fatalf("ui catalog = %s, want only album: thief's interface is refused", catalogSummary(got))
	}
}

func TestUICatalogIsAnEmptyArrayWithoutAPlugin(t *testing.T) {
	got := uiCatalogOf(uiServedFor(nil, nil, nil), i18n.English, slog.New(slog.DiscardHandler))
	if got == nil || len(got) != 0 {
		t.Fatalf("ui catalog without a plugin holds %d bundles, want an empty array", len(got))
	}
}

func TestUICatalogLeavesOutACatalogOverTheLimit(t *testing.T) {
	oversized := `[{"id":"album.label","other":"` + strings.Repeat("a", uiCatalogMaxBytes) + `"}]`
	plugin := uiCatalogPlugin(t, "album", fstest.MapFS{"en.json": {Data: []byte(oversized)}})
	var logs bytes.Buffer
	served, rejected := uiServedBy(nil, []contracts.Plugin{plugin}, slog.New(slog.NewTextHandler(&logs, nil)))
	if len(served) != 0 || len(rejected) != 1 {
		t.Fatalf("served = %d, rejected = %+v, want the oversized catalog left out", len(served), rejected)
	}
	if !strings.Contains(logs.String(), "plugin interface left out") {
		t.Fatalf("log = %q, want a warning for the oversized catalog", logs.String())
	}
}

func TestUICatalogIsBuiltOncePerLanguage(t *testing.T) {
	var built []i18n.Language
	catalogs := newUICatalogs(func(lang i18n.Language) protocol.UICatalog {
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

func TestUICatalogVerbAnswersInTheLanguageOfItsCaller(t *testing.T) {
	reg, _, err := buildRegistryWithConnectors(t, io.Discard, nil, nil, nil)
	if err != nil {
		t.Fatalf("the host did not start: %v", err)
	}
	contracts.Default.Register(uiCatalogPlugin(t, "catalogdemo", fstest.MapFS{
		"en.json": {Data: []byte(`[{"id":"catalogdemo.label","other":"Demo"}]`)},
		"fr.json": {Data: []byte(`[{"id":"catalogdemo.label","other":"Demonstration"}]`)},
	}))
	out, err := dispatchText(clitext.WithCallerLanguage(t.Context(), "fr"), reg, []string{"ui", "catalog"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `"Demonstration"`) {
		t.Fatalf("ui catalog answered %d bytes, want the French text of catalogdemo", len(out))
	}
}

func catalogSummary(catalog protocol.UICatalog) string {
	parts := make([]string, 0, len(catalog))
	for _, bundle := range catalog {
		parts = append(parts, fmt.Sprintf("%s/%s/%d messages", bundle.Kind, bundle.Language, len(bundle.Messages)))
	}
	return fmt.Sprintf("%d bundles [%s]", len(catalog), strings.Join(parts, ", "))
}
