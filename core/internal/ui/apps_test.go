package ui

import (
	"context"
	"encoding/hex"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
)

const (
	plainApp  = `{"declaration":{},"catalog":{"en":[{"id":"album.label","other":"Album"}],"fr":[{"id":"album.label","other":"Album"}]}}`
	textBlock = `{"type":"markdown","text":"chess.board.text"}`
)

func create(ctx context.Context, apps *Apps, id, document string) error {
	return apps.Set(ctx, id, Content(document), Expected{})
}

func replace(ctx context.Context, apps *Apps, id, document, revision string) error {
	return apps.Set(ctx, id, Content(document), Expected{Revision: revision, Given: true})
}

func revisionOf(ctx context.Context, t *testing.T, apps *Apps, id string) string {
	t.Helper()
	app, err := apps.Get(ctx, id)
	if err != nil {
		t.Fatalf("get %s = %v", id, err)
	}
	return app.Revision()
}

func listed(ctx context.Context, t *testing.T, apps *Apps) []AppSummary {
	t.Helper()
	summaries, err := apps.List(ctx)
	if err != nil {
		t.Fatalf("list = %v", err)
	}
	return summaries
}

func appPath(t *testing.T, apps *Apps, person, id string) string {
	t.Helper()
	dir, err := apps.dirOf(caller(person))
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(dir, id+fileSuffix)
}

func chessApp(block string) string {
	return `{"declaration":{"widgets":[{"id":"chess.board","title":"chess.board.title","root":` + block + `}]},"catalog":{"en":[{"id":"chess.board.title","other":"Board"},{"id":"chess.board.text","other":"Nothing yet."}],"fr":[{"id":"chess.board.title","other":"Plateau"},{"id":"chess.board.text","other":"Rien pour l'instant."}]}}`
}

func numberedApp(index int) string {
	return "app-" + string(rune('a'+index/26)) + string(rune('a'+index%26))
}

func TestAppsRefuseWhatTheyCannotKeep(t *testing.T) {
	apps := newTestApps(t, drawingPlugin(t, "album", func(*contracts.UIDeclaration) {}))
	cases := []struct {
		name     string
		caller   string
		id       string
		document string
		want     error
	}{
		{"caller linked to no person", "nobody", "chess", plainApp, ErrAppNoPerson},
		{"identifier with capitals", "alex", "Chess", plainApp, ErrAppID},
		{"identifier starting with a hyphen", "alex", "-chess", plainApp, ErrAppID},
		{"identifier with a path", "alex", "../x", plainApp, ErrAppID},
		{"not JSON", "alex", "chess", `{declaration`, ErrAppNotJSON},
		{"JSON followed by text", "alex", "chess", plainApp + ` x`, ErrAppNotJSON},
		{"too large", "alex", "chess", strings.Repeat("a", appMaxBytes+1), ErrAppTooLarge},
		{"no declaration", "alex", "chess", `{"catalog":{"en":[]}}`, ErrAppInvalid},
		{"declaration the contract refuses", "alex", "chess", `{"declaration":"text","catalog":{"en":[]}}`, ErrAppInvalid},
		{"no english catalog", "alex", "chess", `{"declaration":{},"catalog":{"fr":[]}}`, ErrAppInvalid},
		{"identifier of an installed plugin kind", "alex", "album", plainApp, ErrAppCollides},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := create(caller(tc.caller), apps, tc.id, tc.document); !errors.Is(err, tc.want) {
				t.Fatalf("set = %v, want %v", err, tc.want)
			}
		})
	}
	if kept := listed(caller("alex"), t, apps); len(kept) != 0 {
		t.Fatalf("list after refusals = %+v, want none", kept)
	}
}

func TestAppsKeepAValidDocumentByteForByte(t *testing.T) {
	apps := newTestApps(t)
	ctx := caller("alex")
	if err := create(ctx, apps, "chess", plainApp); err != nil {
		t.Fatalf("set = %v", err)
	}
	app, err := apps.Get(ctx, "chess")
	if err != nil {
		t.Fatalf("get = %v", err)
	}
	if string(app) != plainApp {
		t.Fatalf("get = %s, want the stored document", app)
	}
}

func TestAppsRefuseToReplaceWithoutARevision(t *testing.T) {
	apps := newTestApps(t)
	ctx := caller("alex")
	if err := create(ctx, apps, "chess", plainApp); err != nil {
		t.Fatalf("create = %v", err)
	}
	if err := create(ctx, apps, "chess", chessApp(textBlock)); !errors.Is(err, ErrAppExists) {
		t.Fatalf("replace without a revision = %v, want %v", err, ErrAppExists)
	}
	if err := replace(ctx, apps, "chess", chessApp(textBlock), "stale"); !errors.Is(err, ErrAppStale) {
		t.Fatalf("replace with a stale revision = %v, want %v", err, ErrAppStale)
	}
	if err := replace(ctx, apps, "chess", chessApp(textBlock), revisionOf(ctx, t, apps, "chess")); err != nil {
		t.Fatalf("replace with the current revision = %v", err)
	}
}

func TestAppsListSaysWhichAppsAreServed(t *testing.T) {
	apps := newTestApps(t)
	ctx := caller("alex")
	if err := create(ctx, apps, "chess", plainApp); err != nil {
		t.Fatalf("set = %v", err)
	}
	if got := listed(ctx, t, apps); len(got) != 1 || !got[0].Served {
		t.Fatalf("list = %+v, want chess served", got)
	}
	collided := NewApps(apps.dir, linkedPerson, installed(nil, drawingPlugin(t, "chess", func(*contracts.UIDeclaration) {})), slog.New(slog.DiscardHandler))
	if got := listed(ctx, t, collided); len(got) != 1 || got[0].Served {
		t.Fatalf("list with a plugin of the same kind = %+v, want chess not served", got)
	}
}

func TestAppsAreKeptPerPerson(t *testing.T) {
	apps := newTestApps(t)
	alex, sam := caller("alex"), caller("sam")
	if err := create(alex, apps, "chess", plainApp); err != nil {
		t.Fatalf("set = %v", err)
	}
	if _, err := apps.Get(sam, "chess"); !errors.Is(err, ErrAppMissing) {
		t.Fatalf("sam reads alex's app: get = %v, want %v", err, ErrAppMissing)
	}
	if got := apps.served(sam); len(got) != 0 {
		t.Fatalf("sam is served %d apps, want none", len(got))
	}
	if got := apps.served(alex); len(got) != 1 {
		t.Fatalf("alex is served %d apps, want 1", len(got))
	}
	if err := apps.Delete(sam, "chess", Expected{}); !errors.Is(err, ErrAppMissing) {
		t.Fatalf("sam deletes alex's app: delete = %v, want %v", err, ErrAppMissing)
	}
	if got := apps.served(alex); len(got) != 1 {
		t.Fatalf("alex's app vanished after sam's delete")
	}
}

func TestAppsCapTheNumberPerPerson(t *testing.T) {
	apps := newTestApps(t)
	ctx := caller("alex")
	for index := range appMaxCount {
		if err := create(ctx, apps, numberedApp(index), plainApp); err != nil {
			t.Fatalf("set %d = %v", index, err)
		}
	}
	if err := create(ctx, apps, "one-too-many", plainApp); !errors.Is(err, ErrAppLimit) {
		t.Fatalf("set beyond the cap = %v, want %v", err, ErrAppLimit)
	}
	if err := replace(ctx, apps, numberedApp(0), plainApp, revisionOf(ctx, t, apps, numberedApp(0))); err != nil {
		t.Fatalf("replacing an app at the cap = %v, want nil", err)
	}
	if err := create(caller("sam"), apps, "one-too-many", plainApp); err != nil {
		t.Fatalf("the cap of alex limits sam: %v", err)
	}
}

func TestAppsGuardTheRevision(t *testing.T) {
	apps := newTestApps(t)
	ctx := caller("alex")
	if err := create(ctx, apps, "chess", plainApp); err != nil {
		t.Fatalf("set = %v", err)
	}
	if err := replace(ctx, apps, "chess", plainApp, "stale"); !errors.Is(err, ErrAppStale) {
		t.Fatalf("set with a stale revision = %v, want %v", err, ErrAppStale)
	}
	if err := apps.Delete(ctx, "chess", Expected{Revision: "stale", Given: true}); !errors.Is(err, ErrAppStale) {
		t.Fatalf("delete with a stale revision = %v, want %v", err, ErrAppStale)
	}
	if err := apps.Delete(ctx, "chess", Expected{}); err != nil {
		t.Fatalf("delete = %v", err)
	}
	if err := apps.Delete(ctx, "chess", Expected{}); !errors.Is(err, ErrAppMissing) {
		t.Fatalf("second delete = %v, want %v", err, ErrAppMissing)
	}
}

func TestAppsGetAndDeleteRefuseBadIdentifiers(t *testing.T) {
	apps := newTestApps(t)
	ctx := caller("alex")
	for _, id := range []string{"../x", "Chess"} {
		if _, err := apps.Get(ctx, id); !errors.Is(err, ErrAppID) {
			t.Fatalf("get %q = %v, want %v", id, err, ErrAppID)
		}
		if err := apps.Delete(ctx, id, Expected{}); !errors.Is(err, ErrAppID) {
			t.Fatalf("delete %q = %v, want %v", id, err, ErrAppID)
		}
	}
}

func TestAppsLeaveOutAStoredAppTheContractNowRefuses(t *testing.T) {
	apps := newTestApps(t)
	ctx := caller("alex")
	if err := create(ctx, apps, "chess", plainApp); err != nil {
		t.Fatalf("set = %v", err)
	}
	if err := os.WriteFile(appPath(t, apps, "alex", "chess"), []byte(`{"declaration":"text","catalog":{"en":[]}}`), fileMode); err != nil {
		t.Fatal(err)
	}
	fresh := NewApps(apps.dir, linkedPerson, installed(nil), slog.New(slog.DiscardHandler))
	if got := fresh.served(ctx); len(got) != 0 {
		t.Fatalf("served %d apps, want the invalid one left out", len(got))
	}
}

func TestAppsAreServedWithTheirOwnCatalog(t *testing.T) {
	apps := newTestApps(t)
	ctx := caller("alex")
	if err := create(ctx, apps, "chess", plainApp); err != nil {
		t.Fatalf("set = %v", err)
	}
	served := apps.served(ctx)
	if len(served) != 1 {
		t.Fatalf("served %d apps, want 1", len(served))
	}
	catalog := catalogOf(served, i18n.French, slog.New(slog.DiscardHandler))
	if len(catalog) == 0 {
		t.Fatalf("the app catalog is empty, want its messages")
	}
}

func TestAppsServeFromACacheInvalidatedByWrites(t *testing.T) {
	apps := newTestApps(t)
	ctx := caller("alex")
	if got := apps.served(ctx); len(got) != 0 {
		t.Fatalf("served %d apps before any set, want none", len(got))
	}
	if err := create(ctx, apps, "chess", plainApp); err != nil {
		t.Fatalf("set = %v", err)
	}
	if got := apps.served(ctx); len(got) != 1 {
		t.Fatalf("served %d apps after set, want 1: the cache was not invalidated", len(got))
	}
	if err := apps.Delete(ctx, "chess", Expected{}); err != nil {
		t.Fatalf("delete = %v", err)
	}
	if got := apps.served(ctx); len(got) != 0 {
		t.Fatalf("served %d apps after delete, want none: the cache was not invalidated", len(got))
	}
}

func TestAppsSweepTheStagingFilesAWriteLeftBehind(t *testing.T) {
	dir := t.TempDir()
	personDir := filepath.Join(dir, hex.EncodeToString([]byte("alex")))
	if err := os.MkdirAll(personDir, dirMode); err != nil {
		t.Fatal(err)
	}
	staging := filepath.Join(personDir, ".chess.json.123456")
	if err := os.WriteFile(staging, []byte("{"), fileMode); err != nil {
		t.Fatal(err)
	}
	abandoned := time.Now().Add(-time.Hour)
	if err := os.Chtimes(staging, abandoned, abandoned); err != nil {
		t.Fatal(err)
	}
	NewApps(dir, linkedPerson, installed(nil), slog.New(slog.DiscardHandler))
	if _, err := os.Stat(staging); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("staging file still there: %v", err)
	}
}

func TestTheDocumentTheSkillTeachesIsAccepted(t *testing.T) {
	apps := newTestApps(t)
	document := `{"declaration":{"widgets":[{"id":"chess.board","title":"chess.board.title","root":{"type":"markdown","text":"chess.board.text"}}]},"catalog":{"en":[{"id":"chess.board.title","other":"Board"},{"id":"chess.board.text","other":"Nothing yet."}],"fr":[{"id":"chess.board.title","other":"Plateau"},{"id":"chess.board.text","other":"Rien pour l'instant."}]}}`
	if err := create(caller("alex"), apps, "chess", document); err != nil {
		t.Fatalf("the skill's example = %v", err)
	}
}
