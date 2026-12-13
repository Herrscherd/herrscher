package host

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const uiTestAppDocument = `{"declaration":{},"catalog":{"en":[{"id":"album.label","other":"Album"}],"fr":[{"id":"album.label","other":"Album"}]}}`

func uiTestApps(t *testing.T, plugins ...contracts.Plugin) *uiApps {
	t.Helper()
	dir := t.TempDir()
	store, err := state.LoadState(filepath.Join(dir, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, person := range []string{"alex", "sam"} {
		if err := store.AddPerson(state.Person{ID: person, Identities: []string{"chat:" + person}}); err != nil {
			t.Fatal(err)
		}
	}
	return newUIApps(filepath.Join(dir, uiAppsDir), store, func() []contracts.Plugin { return plugins }, func() []contracts.Cmd { return nil })
}

func uiAppCaller(person string) context.Context {
	return contracts.WithPrincipal(context.Background(), "chat:"+person)
}

func uiAppSet(ctx context.Context, apps *uiApps, id, document string) error {
	_, err := apps.set(ctx, contracts.Input{Args: map[string]string{uiAppIDParam: id, uiAppDocParam: document}})
	return err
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
	if _, err := apps.list(uiAppCaller("alex"), contracts.Input{}); err != nil {
		t.Fatalf("list after refusals = %v", err)
	}
	if stored, err := apps.stored(uiAppCaller("alex")); err != nil || len(stored) != 0 {
		t.Fatalf("stored after refusals = %d apps, %v; want none", len(stored), err)
	}
}

func TestUIAppsAcceptAValidDeclarationAndReturnItsRevision(t *testing.T) {
	apps := uiTestApps(t)
	ctx := uiAppCaller("alex")
	if err := uiAppSet(ctx, apps, "chess", uiTestAppDocument); err != nil {
		t.Fatalf("set = %v", err)
	}
	text, err := cli.Plain(apps.get(ctx, contracts.Input{Args: map[string]string{uiAppIDParam: "chess"}}))
	if err != nil {
		t.Fatalf("get = %v", err)
	}
	if !strings.Contains(text, "album.label") {
		t.Fatalf("get = %q, want the stored app", text)
	}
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
	if err := uiAppSet(ctx, apps, uiTestAppID(0), uiTestAppDocument); err != nil {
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
	if got := apps.served(ctx, slog.New(slog.DiscardHandler)); len(got) != 0 {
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
