package host

import (
	"bytes"
	"context"
	"encoding/hex"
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
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/localized"
	"github.com/Herrscherd/herrscher/internal/atomicfile"
)

const (
	uiAppsGroup           = "apps"
	uiAppsDir             = "apps"
	uiAppIDParam          = "id"
	uiAppDocParam         = "app"
	uiAppMaxCount         = 32
	uiAppMaxBytes         = 256 << 10
	uiAppMaxIDLength      = 48
	uiAppFileMode         = 0o600
	uiAppDirMode          = 0o700
	uiAppReadOnlyDirMode  = fs.FileMode(0o555)
	uiAppReadOnlyFileMode = fs.FileMode(0o444)
	uiAppFileSuffix       = ".json"
	uiAppDeclaration      = contracts.UIDeclarationFile
	uiAppCatalogSuffix    = ".json"
)

var (
	errUIAppTooLarge      = localized.NewSentinel(clitext.HostFaultUIAppTooLarge, "the app is larger than 256 KiB")
	errUIAppNotJSON       = localized.NewSentinel(clitext.HostFaultUIAppNotJSON, "the app is not a JSON document with a declaration and a catalog")
	errUIAppID            = localized.NewSentinel(clitext.HostFaultUIAppID, "the app identifier is 1 to 48 lowercase letters, digits and hyphens, and does not start or end with a hyphen")
	errUIAppInvalid       = localized.NewSentinel(clitext.HostFaultUIAppInvalid, "the app is refused by the interface contract: check its declaration and its english catalog")
	errUIAppCollides      = localized.NewSentinel(clitext.HostFaultUIAppCollides, "the app identifier is the kind of an installed plugin, or overlaps its namespace: choose another")
	errUIAppLimit         = localized.NewSentinel(clitext.HostFaultUIAppLimit, "this person already has 32 apps: delete one before adding another")
	errUIAppExists        = localized.NewSentinel(clitext.HostFaultUIAppExists, "this person already has an app with this identifier: read it with ui apps get, then set it again with --if-revision to replace it")
	errUIAppMissing       = localized.NewSentinel(clitext.HostFaultUIAppMissing, "this person has no app with this identifier")
	errUIAppRevisionStale = localized.NewSentinel(clitext.HostFaultUIAppRevisionStale, "the app changed since it was read: read it again, merge your changes, then retry")
	errUIAppNoPerson      = localized.NewSentinel(clitext.HostFaultUIAppNoPerson, "this caller is linked to no person, so it has no apps: link it with `person link`")
)

type uiApps struct {
	dir     string
	store   *state.State
	plugins func() []contracts.Plugin
	verbs   func() []contracts.UIVerb
	mu      sync.Mutex
	cacheMu sync.Mutex
	version uint64
	views   map[string][]uiServed
}

type uiStoredApp struct {
	ID  string
	Raw []byte
}

type uiAppSummary struct {
	ID       string `json:"id"`
	Revision string `json:"revision"`
	Served   bool   `json:"served"`
}

type uiAppRead struct {
	Revision string          `json:"revision"`
	App      json.RawMessage `json:"app"`
}

type uiAppDocument struct {
	Declaration json.RawMessage            `json:"declaration"`
	Catalog     map[string]json.RawMessage `json:"catalog"`
}

func newUIApps(dir string, store *state.State, plugins func() []contracts.Plugin, verbs func() []contracts.UIVerb) *uiApps {
	sweepUIAppDirs(dir)
	return &uiApps{dir: dir, store: store, plugins: plugins, verbs: verbs, views: make(map[string][]uiServed)}
}

func sweepUIAppDirs(dir string) {
	people, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	if err != nil {
		obs.LogCleanup(err)
		return
	}
	for _, person := range people {
		if person.IsDir() {
			obs.LogCleanup(sweepDirStaging(filepath.Join(dir, person.Name()), uiAppFileSuffix))
		}
	}
}

func (a *uiApps) list(log *slog.Logger) func(context.Context, contracts.Input) (contracts.Result, error) {
	return func(ctx context.Context, _ contracts.Input) (contracts.Result, error) {
		stored, err := a.stored(ctx)
		if err != nil {
			return contracts.Result{}, err
		}
		servedIDs := make(map[string]bool)
		served := a.served(ctx, log)
		for index := range served {
			servedIDs[served[index].plugin.Manifest.Kind] = true
		}
		summaries := make([]uiAppSummary, 0, len(stored))
		for _, app := range stored {
			summaries = append(summaries, uiAppSummary{ID: app.ID, Revision: uiRevisionOf(app.Raw), Served: servedIDs[app.ID]})
		}
		raw, err := json.Marshal(summaries)
		if err != nil {
			return contracts.Result{}, err
		}
		return contracts.DataResult(string(raw)), nil
	}
}

func (a *uiApps) get(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	appID := input.Get(uiAppIDParam)
	if err := parseUIAppID(appID); err != nil {
		return contracts.Result{}, err
	}
	var raw []byte
	err := a.withRoot(ctx, false, func(root *os.Root) error {
		var readErr error
		raw, readErr = root.ReadFile(appID + uiAppFileSuffix)
		return readErr
	})
	if errors.Is(err, fs.ErrNotExist) {
		return contracts.Result{}, errUIAppMissing
	}
	if err != nil {
		return contracts.Result{}, err
	}
	envelope, err := json.Marshal(uiAppRead{Revision: uiRevisionOf(raw), App: raw})
	if err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(string(envelope)), nil
}

func (a *uiApps) set(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	appID := input.Get(uiAppIDParam)
	if err := parseUIAppID(appID); err != nil {
		return contracts.Result{}, err
	}
	raw := []byte(input.Get(uiAppDocParam))
	if len(raw) > uiAppMaxBytes {
		return contracts.Result{}, errUIAppTooLarge
	}
	if _, err := uiAppChecked(appID, raw, a.plugins(), a.verbs()); err != nil {
		return contracts.Result{}, err
	}
	path, err := a.pathOf(ctx, appID)
	if err != nil {
		return contracts.Result{}, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.withRoot(ctx, true, func(root *os.Root) error {
		return a.checkSlot(ctx, root, appID, input)
	}); err != nil {
		return contracts.Result{}, err
	}
	if err := atomicfile.Write(path, raw, uiAppFileMode); err != nil {
		return contracts.Result{}, err
	}
	a.invalidate()
	return contracts.DataResult(uiRevisionOf(raw)), nil
}

func (a *uiApps) checkSlot(ctx context.Context, root *os.Root, appID string, input contracts.Input) error {
	current, err := readUIAppFile(root, appID+uiAppFileSuffix)
	if err != nil {
		return err
	}
	expected, guarded := input.Lookup(uiIfRevisionParam)
	if current != nil {
		if !guarded {
			return errUIAppExists
		}
		if uiRevisionOf(current) != expected {
			return errUIAppRevisionStale
		}
		return nil
	}
	if guarded {
		return errUIAppMissing
	}
	stored, err := a.stored(ctx)
	if err != nil {
		return err
	}
	if len(stored) >= uiAppMaxCount {
		return errUIAppLimit
	}
	return nil
}

func (a *uiApps) delete(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	appID := input.Get(uiAppIDParam)
	if err := parseUIAppID(appID); err != nil {
		return contracts.Result{}, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	err := a.withRoot(ctx, false, func(root *os.Root) error {
		current, readErr := readUIAppFile(root, appID+uiAppFileSuffix)
		if readErr != nil {
			return readErr
		}
		if current == nil {
			return errUIAppMissing
		}
		if expected, guarded := input.Lookup(uiIfRevisionParam); guarded && uiRevisionOf(current) != expected {
			return errUIAppRevisionStale
		}
		return root.Remove(appID + uiAppFileSuffix)
	})
	if errors.Is(err, fs.ErrNotExist) {
		return contracts.Result{}, errUIAppMissing
	}
	if err != nil {
		return contracts.Result{}, err
	}
	a.invalidate()
	return contracts.Result{}, nil
}

func (a *uiApps) served(ctx context.Context, log *slog.Logger) []uiServed {
	dir, err := a.dirOf(ctx)
	if err != nil {
		return nil
	}
	served, version, found := a.cached(dir)
	if found {
		return served
	}
	stored, err := a.stored(ctx)
	if err != nil {
		log.Warn("user apps left out", "err", err)
		return nil
	}
	served = a.check(stored, log)
	a.remember(dir, version, served)
	return served
}

func (a *uiApps) check(stored []uiStoredApp, log *slog.Logger) []uiServed {
	plugins, verbs := a.plugins(), a.verbs()
	served := []uiServed{}
	for _, app := range stored {
		entry, err := uiAppChecked(app.ID, app.Raw, plugins, verbs)
		if err != nil {
			log.Warn("user app left out", "app", app.ID, "err", err)
			continue
		}
		served = append(served, entry)
	}
	return served
}

func (a *uiApps) cached(dir string) ([]uiServed, uint64, bool) {
	a.cacheMu.Lock()
	defer a.cacheMu.Unlock()
	served, found := a.views[dir]
	return served, a.version, found
}

func (a *uiApps) remember(dir string, version uint64, served []uiServed) {
	a.cacheMu.Lock()
	defer a.cacheMu.Unlock()
	if version == a.version {
		a.views[dir] = served
	}
}

func (a *uiApps) invalidate() {
	a.cacheMu.Lock()
	defer a.cacheMu.Unlock()
	a.version++
	clear(a.views)
}

func (a *uiApps) stored(ctx context.Context) ([]uiStoredApp, error) {
	var stored []uiStoredApp
	err := a.withRoot(ctx, false, func(root *os.Root) error {
		entries, err := fs.ReadDir(root.FS(), ".")
		if err != nil {
			return err
		}
		for _, entry := range entries {
			appID, named := strings.CutSuffix(entry.Name(), uiAppFileSuffix)
			if !named || entry.IsDir() || parseUIAppID(appID) != nil {
				continue
			}
			raw, readErr := root.ReadFile(entry.Name())
			if readErr != nil {
				return readErr
			}
			stored = append(stored, uiStoredApp{ID: appID, Raw: raw})
		}
		return nil
	})
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return stored, err
}

func (a *uiApps) withRoot(ctx context.Context, create bool, use func(*os.Root) error) error {
	dir, err := a.dirOf(ctx)
	if err != nil {
		return err
	}
	if create {
		if mkErr := os.MkdirAll(dir, uiAppDirMode); mkErr != nil {
			return mkErr
		}
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	return errors.Join(use(root), root.Close())
}

func (a *uiApps) dirOf(ctx context.Context) (string, error) {
	person := uiPersonOf(a.store, authz.PrincipalFrom(ctx))
	if person == "" {
		return "", errUIAppNoPerson
	}
	return filepath.Join(a.dir, hex.EncodeToString([]byte(person))), nil
}

func (a *uiApps) pathOf(ctx context.Context, appID string) (string, error) {
	dir, err := a.dirOf(ctx)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, appID+uiAppFileSuffix), nil
}

func readUIAppFile(root *os.Root, name string) ([]byte, error) {
	raw, err := root.ReadFile(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return raw, err
}

func uiAppChecked(appID string, raw []byte, plugins []contracts.Plugin, verbs []contracts.UIVerb) (uiServed, error) {
	if uiAppCollides(appID, plugins) {
		return uiServed{}, errUIAppCollides
	}
	doc, err := parseUIAppDocument(raw)
	if err != nil {
		return uiServed{}, err
	}
	catalog, err := doc.catalog()
	if err != nil {
		return uiServed{}, err
	}
	app := contracts.Plugin{
		Manifest: contracts.Manifest{Kind: appID},
		UI:       uiAppFS{uiAppDeclaration: doc.Declaration},
		Catalog:  catalog,
	}
	bundle, err := contracts.LoadUI(&app)
	if err != nil {
		return uiServed{}, fmt.Errorf("%w: %w", errUIAppInvalid, err)
	}
	if err := bundle.CheckVerbs(verbsOpenToApps(verbs)); err != nil {
		return uiServed{}, fmt.Errorf("%w: %w", errUIAppInvalid, err)
	}
	return uiServed{plugin: &app, bundle: bundle}, nil
}

func verbsOpenToApps(verbs []contracts.UIVerb) []contracts.UIVerb {
	return slices.DeleteFunc(slices.Clone(verbs), func(verb contracts.UIVerb) bool { return !verb.Reach.All() })
}

func uiAppCollides(appID string, plugins []contracts.Plugin) bool {
	for index := range plugins {
		kind := plugins[index].Manifest.Kind
		if kind == appID || strings.HasPrefix(kind, appID+".") {
			return true
		}
	}
	return false
}

func parseUIAppID(appID string) error {
	if appID == "" || len(appID) > uiAppMaxIDLength || appID[0] == '-' || appID[len(appID)-1] == '-' {
		return errUIAppID
	}
	for _, char := range appID {
		if !uiAppIDRune(char) {
			return errUIAppID
		}
	}
	return nil
}

func uiAppIDRune(char rune) bool {
	return (char >= 'a' && char <= 'z') || (char >= '0' && char <= '9') || char == '-'
}

func parseUIAppDocument(raw []byte) (uiAppDocument, error) {
	var doc uiAppDocument
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&doc); err != nil {
		return uiAppDocument{}, fmt.Errorf("%w: %w", errUIAppNotJSON, err)
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return uiAppDocument{}, errUIAppNotJSON
	}
	if len(doc.Declaration) == 0 {
		return uiAppDocument{}, errUIAppInvalid
	}
	return doc, nil
}

func (d uiAppDocument) catalog() (uiAppFS, error) {
	files := make(uiAppFS, len(d.Catalog))
	for name, messages := range d.Catalog {
		lang, err := i18n.ParseLanguage(name)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", errUIAppInvalid, err)
		}
		files[lang.String()+uiAppCatalogSuffix] = messages
	}
	if _, found := files[i18n.English.String()+uiAppCatalogSuffix]; !found {
		return nil, errUIAppInvalid
	}
	return files, nil
}

type uiAppFS map[string][]byte

func (files uiAppFS) Open(name string) (fs.File, error) {
	if name == "." {
		return &uiAppDir{entries: files.entries(), info: uiAppInfo{name: ".", dir: true}}, nil
	}
	data, found := files[name]
	if !found {
		return nil, fs.ErrNotExist
	}
	return &uiAppFile{Reader: bytes.NewReader(data), info: uiAppInfo{name: name, size: int64(len(data))}}, nil
}

func (files uiAppFS) entries() []fs.DirEntry {
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	slices.Sort(names)
	entries := make([]fs.DirEntry, 0, len(names))
	for _, name := range names {
		entries = append(entries, fs.FileInfoToDirEntry(uiAppInfo{name: name, size: int64(len(files[name]))}))
	}
	return entries
}

type uiAppInfo struct {
	name string
	size int64
	dir  bool
}

func (i uiAppInfo) Name() string { return i.name }

func (i uiAppInfo) Size() int64 { return i.size }

func (i uiAppInfo) Mode() fs.FileMode {
	if i.dir {
		return fs.ModeDir | uiAppReadOnlyDirMode
	}
	return uiAppReadOnlyFileMode
}

func (i uiAppInfo) ModTime() time.Time { return time.Time{} }

func (i uiAppInfo) IsDir() bool { return i.dir }

func (i uiAppInfo) Sys() any { return nil }

type uiAppFile struct {
	*bytes.Reader

	info uiAppInfo
}

func (f *uiAppFile) Stat() (fs.FileInfo, error) { return f.info, nil }

func (f *uiAppFile) Close() error { return nil }

type uiAppDir struct {
	entries []fs.DirEntry
	info    uiAppInfo
}

func (d *uiAppDir) Stat() (fs.FileInfo, error) { return d.info, nil }

func (d *uiAppDir) Read([]byte) (int, error) { return 0, fs.ErrInvalid }

func (d *uiAppDir) Close() error { return nil }

func (d *uiAppDir) ReadDir(count int) ([]fs.DirEntry, error) {
	if count > 0 && len(d.entries) == 0 {
		return nil, io.EOF
	}
	if count <= 0 || count > len(d.entries) {
		count = len(d.entries)
	}
	batch := d.entries[:count]
	d.entries = d.entries[count:]
	return batch, nil
}
