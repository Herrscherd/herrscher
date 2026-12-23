package host

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/protocol"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	uiTestAppDocument = `{"declaration":{},"catalog":{"en":[{"id":"album.label","other":"Album"}],"fr":[{"id":"album.label","other":"Album"}]}}`
	uiTestTextBlock   = `{"type":"markdown","text":"chess.board.text"}`
)

func uiTestChessDocument(block string) string {
	return `{"declaration":{"widgets":[{"id":"chess.board","title":"chess.board.title","root":` + block + `}]},"catalog":{"en":[{"id":"chess.board.title","other":"Board"},{"id":"chess.board.text","other":"Nothing yet."}],"fr":[{"id":"chess.board.title","other":"Plateau"},{"id":"chess.board.text","other":"Rien pour l'instant."}]}}`
}

func uiTestPeople(t *testing.T, dir string) *state.State {
	t.Helper()
	store, err := state.LoadState(filepath.Join(dir, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, person := range []string{"alex", "sam"} {
		if err := store.AddPerson(state.Person{ID: person, Identities: []string{"chat:" + person}}); err != nil {
			t.Fatal(err)
		}
	}
	return store
}

func uiTestApps(t *testing.T, plugins ...contracts.Plugin) *uiApps {
	t.Helper()
	return uiTestAppsOwned(t, nil, plugins...)
}

func uiTestAppsOwned(t *testing.T, cmds []contracts.Cmd, plugins ...contracts.Plugin) *uiApps {
	t.Helper()
	dir := t.TempDir()
	store := uiTestPeople(t, dir)
	verbs := func() []contracts.UIVerb {
		return verbOwners{contributed: func([]string) bool { return true }}.verbs(cmds, plugins)
	}
	return newUIApps(filepath.Join(dir, uiAppsDir), store, func() []contracts.Plugin { return plugins }, verbs)
}

func uiTestVerbs(t *testing.T, stateDir string, store *state.State, plugins ...contracts.Plugin) map[string]contracts.Cmd {
	t.Helper()
	return uiTestVerbsIn(t, cli.NewRegistry(clitext.NewMessages()), stateDir, store, plugins...)
}

func uiTestVerbsIn(t *testing.T, reg *cli.Registry, stateDir string, store *state.State, plugins ...contracts.Plugin) map[string]contracts.Cmd {
	t.Helper()
	cmds := uiTestMounted(t, reg, stateDir, store, plugins...)
	verbs := make(map[string]contracts.Cmd, len(cmds))
	for index := range cmds {
		verbs[strings.Join(cmds[index].Path, " ")] = cmds[index]
	}
	return verbs
}

func uiTestMounted(t *testing.T, reg *cli.Registry, stateDir string, store *state.State, plugins ...contracts.Plugin) []contracts.Cmd {
	t.Helper()
	node, _, err := uiFamilyNode(reg, func() []contracts.Plugin { return plugins }, func() []string { return nil }, store, stateDir, func() i18n.Language { return i18n.English }, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatalf("uiFamilyNode: %v", err)
	}
	if err := reg.Mount(contracts.Native(), node); err != nil {
		t.Fatalf("Mount: %v", err)
	}
	return reg.Commands()
}

func uiTestRun(ctx context.Context, t *testing.T, verbs map[string]contracts.Cmd, verb string, args map[string]string) string {
	t.Helper()
	text, err := cli.Plain(verbs[verb].Run(ctx, contracts.Input{Args: args}))
	if err != nil {
		t.Fatalf("%s = %v", verb, err)
	}
	return text
}

func uiTestContributionKinds(t *testing.T, text string) []string {
	t.Helper()
	var bundles protocol.UIContributions
	if err := json.Unmarshal([]byte(text), &bundles); err != nil {
		t.Fatalf("contributions = %q: %v", text, err)
	}
	kinds := make([]string, 0, len(bundles))
	for index := range bundles {
		kinds = append(kinds, bundles[index].Kind)
	}
	return kinds
}

func uiTestCatalogKinds(t *testing.T, text string) []string {
	t.Helper()
	var catalog protocol.UICatalog
	if err := json.Unmarshal([]byte(text), &catalog); err != nil {
		t.Fatalf("catalog = %q: %v", text, err)
	}
	kinds := make([]string, 0, len(catalog))
	for index := range catalog {
		kinds = append(kinds, catalog[index].Kind)
	}
	return kinds
}

func uiAppCaller(person string) context.Context {
	return contracts.WithPrincipal(context.Background(), "chat:"+person)
}

func uiAppSet(ctx context.Context, apps *uiApps, id, document string) error {
	_, err := apps.set(ctx, contracts.Input{Args: map[string]string{uiAppIDParam: id, uiAppDocParam: document}})
	return err
}

func uiAppReplace(ctx context.Context, apps *uiApps, id, document, revision string) error {
	_, err := apps.set(ctx, contracts.Input{Args: map[string]string{uiAppIDParam: id, uiAppDocParam: document, uiIfRevisionParam: revision}})
	return err
}

func uiTestRevision(ctx context.Context, t *testing.T, apps *uiApps, id string) string {
	t.Helper()
	result, err := apps.get(ctx, contracts.Input{Args: map[string]string{uiAppIDParam: id}})
	if err != nil {
		t.Fatalf("get %s = %v", id, err)
	}
	text, err := renderResult(result, true)
	if err != nil {
		t.Fatal(err)
	}
	var read uiAppRead
	if err := json.Unmarshal([]byte(text), &read); err != nil {
		t.Fatalf("get %s = %q: %v", id, text, err)
	}
	return read.Revision
}

func uiAppSetArgs(document string) map[string]string {
	return map[string]string{uiAppIDParam: "chess", uiAppDocParam: document}
}

func TestUIAppsRefuseWhatTheyCannotKeep(t *testing.T) {
	apps := uiTestApps(t, uiTestPlugin(t, "album", func(*contracts.UIDeclaration) {}))
	cases := []struct {
		name     string
		caller   string
		id       string
		document string
		want     error
	}{
		{"caller linked to no person", "nobody", "chess", uiTestAppDocument, errUIAppNoPerson},
		{"identifier with capitals", "alex", "Chess", uiTestAppDocument, errUIAppID},
		{"identifier starting with a hyphen", "alex", "-chess", uiTestAppDocument, errUIAppID},
		{"identifier with a path", "alex", "../x", uiTestAppDocument, errUIAppID},
		{"not JSON", "alex", "chess", `{declaration`, errUIAppNotJSON},
		{"JSON followed by text", "alex", "chess", uiTestAppDocument + ` x`, errUIAppNotJSON},
		{"too large", "alex", "chess", strings.Repeat("a", uiAppMaxBytes+1), errUIAppTooLarge},
		{"no declaration", "alex", "chess", `{"catalog":{"en":[]}}`, errUIAppInvalid},
		{"declaration the contract refuses", "alex", "chess", `{"declaration":"text","catalog":{"en":[]}}`, errUIAppInvalid},
		{"no english catalog", "alex", "chess", `{"declaration":{},"catalog":{"fr":[]}}`, errUIAppInvalid},
		{"identifier of an installed plugin kind", "alex", "album", uiTestAppDocument, errUIAppCollides},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := uiAppSet(uiAppCaller(tc.caller), apps, tc.id, tc.document); !errors.Is(err, tc.want) {
				t.Fatalf("set = %v, want %v", err, tc.want)
			}
		})
	}
	if _, err := apps.list(slog.New(slog.DiscardHandler))(uiAppCaller("alex"), contracts.Input{}); err != nil {
		t.Fatalf("list after refusals = %v", err)
	}
	if stored, err := apps.stored(uiAppCaller("alex")); err != nil || len(stored) != 0 {
		t.Fatalf("stored after refusals = %d apps, %v; want none", len(stored), err)
	}
}

func TestUIAppsBindOnlyToReadsOpenToEveryInterface(t *testing.T) {
	noop := func(context.Context, contracts.Input) (contracts.Result, error) { return contracts.Result{}, nil }
	cmds := mountedCmds(t,
		contracts.Family(mustName(t, "album"), contracts.RoleOperator, contracts.Leaf(mustName(t, "count"), contracts.EffectRead, noop)),
		contracts.Family(mustName(t, "ui"), contracts.RoleOperator, contracts.Group(mustName(t, "prefs"), contracts.Leaf(mustName(t, "set"), contracts.EffectWrite, noop))),
		contracts.Family(mustName(t, "session"), contracts.RoleOperator, contracts.Leaf(mustName(t, "list"), contracts.EffectRead, noop).Reach(contracts.UIReachAll())),
		contracts.Family(mustName(t, "memory"), contracts.RoleOperator, contracts.Leaf(mustName(t, "list"), contracts.EffectRead, noop)),
		contracts.Family(mustName(t, "memo"), contracts.RoleOperator, contracts.Leaf(mustName(t, "put"), contracts.EffectWrite, noop).Reach(contracts.UIReachAll())),
		contracts.Family(mustName(t, "notes"), contracts.RoleOperator,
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
			apps := uiTestAppsOwned(t, cmds, uiTestPlugin(t, "album", func(*contracts.UIDeclaration) {}))
			err := uiAppSet(uiAppCaller("alex"), apps, "chess", uiTestChessDocument(tc.block))
			if tc.refused && !errors.Is(err, errUIAppInvalid) {
				t.Fatalf("set = %v, want %v", err, errUIAppInvalid)
			}
			if !tc.refused && err != nil {
				t.Fatalf("set = %v, want nil", err)
			}
		})
	}
}

func TestUIAppsAcceptAValidDeclarationAndReturnItsRevision(t *testing.T) {
	apps := uiTestApps(t)
	ctx := uiAppCaller("alex")
	want := uiRevisionOf([]byte(uiTestAppDocument))
	setText, err := cli.Plain(apps.set(ctx, contracts.Input{Args: uiAppSetArgs(uiTestAppDocument)}))
	if err != nil {
		t.Fatalf("set = %v", err)
	}
	if setText != want {
		t.Fatalf("set answered revision %q, want %q", setText, want)
	}
	text, err := cli.Plain(apps.get(ctx, contracts.Input{Args: map[string]string{uiAppIDParam: "chess"}}))
	if err != nil {
		t.Fatalf("get = %v", err)
	}
	var read uiAppRead
	if err := json.Unmarshal([]byte(text), &read); err != nil {
		t.Fatalf("get = %q: %v", text, err)
	}
	if read.Revision != want {
		t.Fatalf("get revision = %q, want %q", read.Revision, want)
	}
	if string(read.App) != uiTestAppDocument {
		t.Fatalf("get app = %s, want the stored document", read.App)
	}
}

func TestUIAppsRefuseToReplaceWithoutARevision(t *testing.T) {
	apps := uiTestApps(t)
	ctx := uiAppCaller("alex")
	if err := uiAppSet(ctx, apps, "chess", uiTestAppDocument); err != nil {
		t.Fatalf("create = %v", err)
	}
	if err := uiAppSet(ctx, apps, "chess", uiTestChessDocument(uiTestTextBlock)); !errors.Is(err, errUIAppExists) {
		t.Fatalf("replace without a revision = %v, want %v", err, errUIAppExists)
	}
	if err := uiAppReplace(ctx, apps, "chess", uiTestChessDocument(uiTestTextBlock), "stale"); !errors.Is(err, errUIAppRevisionStale) {
		t.Fatalf("replace with a stale revision = %v, want %v", err, errUIAppRevisionStale)
	}
	if err := uiAppReplace(ctx, apps, "chess", uiTestChessDocument(uiTestTextBlock), uiTestRevision(ctx, t, apps, "chess")); err != nil {
		t.Fatalf("replace with the current revision = %v", err)
	}
}

func TestUIAppsListSaysWhichAppsAreServed(t *testing.T) {
	apps := uiTestApps(t)
	ctx := uiAppCaller("alex")
	if err := uiAppSet(ctx, apps, "chess", uiTestAppDocument); err != nil {
		t.Fatalf("set = %v", err)
	}
	if got := uiTestListed(ctx, t, apps); len(got) != 1 || !got[0].Served {
		t.Fatalf("list = %+v, want chess served", got)
	}
	collided := newUIApps(apps.dir, apps.store, func() []contracts.Plugin {
		return []contracts.Plugin{uiTestPlugin(t, "chess", func(*contracts.UIDeclaration) {})}
	}, apps.verbs)
	if got := uiTestListed(ctx, t, collided); len(got) != 1 || got[0].Served {
		t.Fatalf("list with a plugin of the same kind = %+v, want chess not served", got)
	}
}

func uiTestListed(ctx context.Context, t *testing.T, apps *uiApps) []uiAppSummary {
	t.Helper()
	result, err := apps.list(slog.New(slog.DiscardHandler))(ctx, contracts.Input{})
	if err != nil {
		t.Fatalf("list = %v", err)
	}
	text, err := renderResult(result, true)
	if err != nil {
		t.Fatal(err)
	}
	var listed []uiAppSummary
	if err := json.Unmarshal([]byte(text), &listed); err != nil {
		t.Fatalf("list = %q: %v", text, err)
	}
	return listed
}

func TestUIAppsAreKeptPerPerson(t *testing.T) {
	apps := uiTestApps(t)
	alex, sam := uiAppCaller("alex"), uiAppCaller("sam")
	if err := uiAppSet(alex, apps, "chess", uiTestAppDocument); err != nil {
		t.Fatalf("set = %v", err)
	}
	if _, err := apps.get(sam, contracts.Input{Args: map[string]string{uiAppIDParam: "chess"}}); !errors.Is(err, errUIAppMissing) {
		t.Fatalf("sam reads alex's app: get = %v, want %v", err, errUIAppMissing)
	}
	if got := apps.served(sam, slog.New(slog.DiscardHandler)); len(got) != 0 {
		t.Fatalf("sam is served %d apps, want none", len(got))
	}
	if got := apps.served(alex, slog.New(slog.DiscardHandler)); len(got) != 1 {
		t.Fatalf("alex is served %d apps, want 1", len(got))
	}
	if _, err := apps.delete(sam, contracts.Input{Args: map[string]string{uiAppIDParam: "chess"}}); !errors.Is(err, errUIAppMissing) {
		t.Fatalf("sam deletes alex's app: delete = %v, want %v", err, errUIAppMissing)
	}
	if got := apps.served(alex, slog.New(slog.DiscardHandler)); len(got) != 1 {
		t.Fatalf("alex's app vanished after sam's delete")
	}
}

func TestUIAppsCapTheNumberPerPerson(t *testing.T) {
	apps := uiTestApps(t)
	ctx := uiAppCaller("alex")
	for index := range uiAppMaxCount {
		if err := uiAppSet(ctx, apps, uiTestAppID(index), uiTestAppDocument); err != nil {
			t.Fatalf("set %d = %v", index, err)
		}
	}
	if err := uiAppSet(ctx, apps, "one-too-many", uiTestAppDocument); !errors.Is(err, errUIAppLimit) {
		t.Fatalf("set beyond the cap = %v, want %v", err, errUIAppLimit)
	}
	if err := uiAppReplace(ctx, apps, uiTestAppID(0), uiTestAppDocument, uiTestRevision(ctx, t, apps, uiTestAppID(0))); err != nil {
		t.Fatalf("replacing an app at the cap = %v, want nil", err)
	}
	if err := uiAppSet(uiAppCaller("sam"), apps, "one-too-many", uiTestAppDocument); err != nil {
		t.Fatalf("the cap of alex limits sam: %v", err)
	}
}

func TestUIAppsGuardTheRevision(t *testing.T) {
	apps := uiTestApps(t)
	ctx := uiAppCaller("alex")
	if err := uiAppSet(ctx, apps, "chess", uiTestAppDocument); err != nil {
		t.Fatalf("set = %v", err)
	}
	stale := contracts.Input{Args: map[string]string{uiAppIDParam: "chess", uiAppDocParam: uiTestAppDocument, uiIfRevisionParam: "stale"}}
	if _, err := apps.set(ctx, stale); !errors.Is(err, errUIAppRevisionStale) {
		t.Fatalf("set with a stale revision = %v, want %v", err, errUIAppRevisionStale)
	}
	if _, err := apps.delete(ctx, contracts.Input{Args: map[string]string{uiAppIDParam: "chess", uiIfRevisionParam: "stale"}}); !errors.Is(err, errUIAppRevisionStale) {
		t.Fatalf("delete with a stale revision = %v, want %v", err, errUIAppRevisionStale)
	}
	if _, err := apps.delete(ctx, contracts.Input{Args: map[string]string{uiAppIDParam: "chess"}}); err != nil {
		t.Fatalf("delete = %v", err)
	}
	if _, err := apps.delete(ctx, contracts.Input{Args: map[string]string{uiAppIDParam: "chess"}}); !errors.Is(err, errUIAppMissing) {
		t.Fatalf("second delete = %v, want %v", err, errUIAppMissing)
	}
}

func TestUIAppsGetAndDeleteRefuseBadIdentifiers(t *testing.T) {
	apps := uiTestApps(t)
	ctx := uiAppCaller("alex")
	for _, id := range []string{"../x", "Chess"} {
		args := map[string]string{uiAppIDParam: id}
		if _, err := apps.get(ctx, contracts.Input{Args: args}); !errors.Is(err, errUIAppID) {
			t.Fatalf("get %q = %v, want %v", id, err, errUIAppID)
		}
		if _, err := apps.delete(ctx, contracts.Input{Args: args}); !errors.Is(err, errUIAppID) {
			t.Fatalf("delete %q = %v, want %v", id, err, errUIAppID)
		}
	}
}

func TestUIAppsLeaveOutAStoredAppTheContractNowRefuses(t *testing.T) {
	apps := uiTestApps(t)
	ctx := uiAppCaller("alex")
	if err := uiAppSet(ctx, apps, "chess", uiTestAppDocument); err != nil {
		t.Fatalf("set = %v", err)
	}
	path, err := apps.pathOf(ctx, "chess")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"declaration":"text","catalog":{"en":[]}}`), uiAppFileMode); err != nil {
		t.Fatal(err)
	}
	fresh := newUIApps(filepath.Dir(filepath.Dir(path)), apps.store, apps.plugins, apps.verbs)
	if got := fresh.served(ctx, slog.New(slog.DiscardHandler)); len(got) != 0 {
		t.Fatalf("served %d apps, want the invalid one left out", len(got))
	}
}

func TestUIAppsAreServedWithTheirOwnCatalog(t *testing.T) {
	apps := uiTestApps(t)
	ctx := uiAppCaller("alex")
	if err := uiAppSet(ctx, apps, "chess", uiTestAppDocument); err != nil {
		t.Fatalf("set = %v", err)
	}
	served := apps.served(ctx, slog.New(slog.DiscardHandler))
	if len(served) != 1 {
		t.Fatalf("served %d apps, want 1", len(served))
	}
	catalog := uiCatalogOf(served, i18n.French, slog.New(slog.DiscardHandler))
	if len(catalog) == 0 {
		t.Fatalf("the app catalog is empty, want its messages")
	}
}

func TestUIAppsServeFromACacheInvalidatedByWrites(t *testing.T) {
	apps := uiTestApps(t)
	ctx := uiAppCaller("alex")
	log := slog.New(slog.DiscardHandler)
	if got := apps.served(ctx, log); len(got) != 0 {
		t.Fatalf("served %d apps before any set, want none", len(got))
	}
	if err := uiAppSet(ctx, apps, "chess", uiTestAppDocument); err != nil {
		t.Fatalf("set = %v", err)
	}
	if got := apps.served(ctx, log); len(got) != 1 {
		t.Fatalf("served %d apps after set, want 1: the cache was not invalidated", len(got))
	}
	if _, err := apps.delete(ctx, contracts.Input{Args: map[string]string{uiAppIDParam: "chess"}}); err != nil {
		t.Fatalf("delete = %v", err)
	}
	if got := apps.served(ctx, log); len(got) != 0 {
		t.Fatalf("served %d apps after delete, want none: the cache was not invalidated", len(got))
	}
}

func TestUIAppsSweepTheStagingFilesAWriteLeftBehind(t *testing.T) {
	dir := t.TempDir()
	personDir := filepath.Join(dir, hex.EncodeToString([]byte("alex")))
	if err := os.MkdirAll(personDir, uiAppDirMode); err != nil {
		t.Fatal(err)
	}
	staging := filepath.Join(personDir, ".chess.json.123456")
	if err := os.WriteFile(staging, []byte("{"), uiAppFileMode); err != nil {
		t.Fatal(err)
	}
	abandoned := time.Now().Add(-time.Hour)
	if err := os.Chtimes(staging, abandoned, abandoned); err != nil {
		t.Fatal(err)
	}
	newUIApps(dir, nil, nil, nil)
	if _, err := os.Stat(staging); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("staging file still there: %v", err)
	}
}

func TestUIAppsReachTheInterfaceVerbsAndLeaveOutWhatTheContractNowRefuses(t *testing.T) {
	stateDir := t.TempDir()
	store := uiTestPeople(t, stateDir)
	plugin := uiTestPlugin(t, "album", func(*contracts.UIDeclaration) {})
	ctx := uiAppCaller("alex")
	appsDir := filepath.Join(stateDir, uiAppsDir, hex.EncodeToString([]byte("alex")))

	verbs := uiTestVerbs(t, stateDir, store, plugin)
	uiTestRun(ctx, t, verbs, "ui apps set", uiAppSetArgs(uiTestChessDocument(uiTestTextBlock)))
	if kinds := uiTestContributionKinds(t, uiTestRun(ctx, t, verbs, "ui contributions", nil)); !slices.Contains(kinds, "chess") {
		t.Fatalf("contributions = %v, want the chess app", kinds)
	}
	if kinds := uiTestCatalogKinds(t, uiTestRun(ctx, t, verbs, "ui catalog", nil)); !slices.Contains(kinds, "chess") {
		t.Fatalf("catalog = %v, want the chess app", kinds)
	}

	if err := os.WriteFile(filepath.Join(appsDir, "chess.json"), []byte(`{"declaration":"text","catalog":{"en":[]}}`), uiAppFileMode); err != nil {
		t.Fatal(err)
	}
	restarted := uiTestVerbs(t, stateDir, store, plugin)
	if kinds := uiTestContributionKinds(t, uiTestRun(ctx, t, restarted, "ui contributions", nil)); slices.Contains(kinds, "chess") {
		t.Fatalf("contributions = %v, want the refused app left out", kinds)
	}
	if kinds := uiTestCatalogKinds(t, uiTestRun(ctx, t, restarted, "ui catalog", nil)); slices.Contains(kinds, "chess") {
		t.Fatalf("catalog = %v, want the refused app left out", kinds)
	}
}

func TestUIAppsBindOnlyToVerbsOpenToEveryInterfaceInTheRegistry(t *testing.T) {
	stateDir := t.TempDir()
	store := uiTestPeople(t, stateDir)
	noop := func(context.Context, contracts.Input) (contracts.Result, error) { return contracts.Result{}, nil }
	reg := cli.NewRegistry(clitext.NewMessages())
	sessionList := contracts.Family(mustName(t, "session"), contracts.RoleOperator, contracts.Leaf(mustName(t, "list"), contracts.EffectRead, noop).Reach(contracts.UIReachAll()))
	if err := reg.Mount(contracts.Native(), sessionList); err != nil {
		t.Fatal(err)
	}
	albumCount := contracts.Family(mustName(t, "album"), contracts.RoleOperator, contracts.Leaf(mustName(t, "count"), contracts.EffectRead, noop).Access(contracts.ResourceConnection))
	if err := reg.Mount(contracts.PluginRoot(), albumCount); err != nil {
		t.Fatal(err)
	}
	verbs := uiTestVerbsIn(t, reg, stateDir, store, uiTestPlugin(t, "album", func(*contracts.UIDeclaration) {}))
	ctx := uiAppCaller("alex")
	cases := []struct {
		name    string
		block   string
		refused bool
	}{
		{"a binding to a plugin verb is refused", `{"type":"markdown","text":"chess.board.text","bind":{"verb":["album","count"]}}`, true},
		{"a binding to a read verb open to every interface is accepted", `{"type":"markdown","text":"chess.board.text","bind":{"verb":["session","list"]}}`, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := verbs["ui apps set"].Run(ctx, contracts.Input{Args: uiAppSetArgs(uiTestChessDocument(tc.block))})
			if tc.refused && !errors.Is(err, errUIAppInvalid) {
				t.Fatalf("set = %v, want %v", err, errUIAppInvalid)
			}
			if !tc.refused && err != nil {
				t.Fatalf("set = %v, want nil", err)
			}
		})
	}
}

func TestUIAppsAreNotServedToSessions(t *testing.T) {
	stateDir := t.TempDir()
	store := uiTestPeople(t, stateDir)
	if err := store.AddSessionInSlot(state.Session{Name: "revue", ChannelID: "c1", Person: "alex"}, nil); err != nil {
		t.Fatal(err)
	}
	verbs := uiTestVerbs(t, stateDir, store, uiTestPlugin(t, "album", func(*contracts.UIDeclaration) {}))
	uiTestRun(uiAppCaller("alex"), t, verbs, "ui apps set", uiAppSetArgs(uiTestChessDocument(uiTestTextBlock)))
	session := context.WithValue(context.Background(), corePrincipalKey{}, authz.SessionPrincipal("revue"))
	if kinds := uiTestContributionKinds(t, uiTestRun(session, t, verbs, "ui contributions", nil)); slices.Contains(kinds, "chess") {
		t.Fatalf("a session linked to alex is served %v, want the plugins only", kinds)
	}
	if kinds := uiTestCatalogKinds(t, uiTestRun(session, t, verbs, "ui catalog", nil)); slices.Contains(kinds, "chess") {
		t.Fatalf("a session linked to alex is served the catalog %v, want the plugins only", kinds)
	}
}

func uiTestAppID(index int) string {
	return "app-" + string(rune('a'+index/26)) + string(rune('a'+index%26))
}

func TestTheDocumentTheSkillTeachesIsAccepted(t *testing.T) {
	apps := uiTestApps(t)
	document := `{"declaration":{"widgets":[{"id":"chess.board","title":"chess.board.title","root":{"type":"markdown","text":"chess.board.text"}}]},"catalog":{"en":[{"id":"chess.board.title","other":"Board"},{"id":"chess.board.text","other":"Nothing yet."}],"fr":[{"id":"chess.board.title","other":"Plateau"},{"id":"chess.board.text","other":"Rien pour l'instant."}]}}`
	if err := uiAppSet(uiAppCaller("alex"), apps, "chess", document); err != nil {
		t.Fatalf("the skill's example = %v", err)
	}
}
