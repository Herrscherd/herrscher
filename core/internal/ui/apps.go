package ui

import (
	"context"
	"encoding/hex"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/localized"
	"github.com/Herrscherd/herrscher/internal/atomicfile"
)

const (
	appMaxCount = 32
	appMaxBytes = 256 << 10
)

// What an app is refused for.
var (
	ErrAppTooLarge = localized.NewSentinel(clitext.HostFaultUIAppTooLarge, "the app is larger than 256 KiB")
	ErrAppNotJSON  = localized.NewSentinel(clitext.HostFaultUIAppNotJSON, "the app is not a JSON document with a declaration and a catalog")
	ErrAppID       = localized.NewSentinel(clitext.HostFaultUIAppID, "the app identifier is 1 to 48 lowercase letters, digits and hyphens, and does not start or end with a hyphen")
	ErrAppInvalid  = localized.NewSentinel(clitext.HostFaultUIAppInvalid, "the app is refused by the interface contract: check its declaration and its english catalog")
	ErrAppCollides = localized.NewSentinel(clitext.HostFaultUIAppCollides, "the app identifier is the kind of an installed plugin, or overlaps its namespace: choose another")
	ErrAppLimit    = localized.NewSentinel(clitext.HostFaultUIAppLimit, "this person already has 32 apps: delete one before adding another")
	ErrAppExists   = localized.NewSentinel(clitext.HostFaultUIAppExists, "this person already has an app with this identifier: read it with ui apps get, then set it again with --if-revision to replace it")
	ErrAppMissing  = localized.NewSentinel(clitext.HostFaultUIAppMissing, "this person has no app with this identifier")
	ErrAppStale    = localized.NewSentinel(clitext.HostFaultUIAppRevisionStale, "the app changed since it was read: read it again, merge your changes, then retry")
	ErrAppNoPerson = localized.NewSentinel(clitext.HostFaultUIAppNoPerson, "this caller is linked to no person, so it has no apps: link it with `person link`")
)

// Apps keeps the small apps each person adds to its own interface: a declaration and its texts, never code.
type Apps struct {
	dir     string
	person  PersonOf
	plugins func() []plugin.Plugin
	verbs   func() []contracts.UIVerb
	log     *slog.Logger
	mu      sync.Mutex
	cacheMu sync.Mutex
	version uint64
	views   map[string][]drawn
}

// AppSummary is one app of a person. Served is false when the app is kept but no longer drawn, for example since a plugin took its identifier.
type AppSummary struct {
	ID       string
	Revision string
	Served   bool
}

type storedApp struct {
	id  string
	raw Content
}

// NewApps returns the apps kept in dir, one folder per person, once cleared of what an interrupted write left there.
func NewApps(dir string, person PersonOf, installed Installed, log *slog.Logger) *Apps {
	sweepApps(dir)
	return &Apps{dir: dir, person: person, plugins: installed.plugins, verbs: installed.verbs, log: log, views: make(map[string][]drawn)}
}

func sweepApps(dir string) {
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
			obs.LogCleanup(atomicfile.SweepDir(filepath.Join(dir, person.Name()), fileSuffix))
		}
	}
}

// List returns the apps of the caller.
func (a *Apps) List(ctx context.Context) ([]AppSummary, error) {
	stored, err := a.stored(ctx)
	if err != nil {
		return nil, err
	}
	drawn := a.served(ctx)
	served := make(map[string]bool, len(drawn))
	for index := range drawn {
		served[drawn[index].bundle.Kind] = true
	}
	summaries := make([]AppSummary, 0, len(stored))
	for _, app := range stored {
		summaries = append(summaries, AppSummary{ID: app.id, Revision: app.raw.Revision(), Served: served[app.id]})
	}
	return summaries, nil
}

// Get returns one app of the caller.
func (a *Apps) Get(ctx context.Context, appID string) (Content, error) {
	if err := checkAppID(appID); err != nil {
		return nil, err
	}
	var raw Content
	err := a.inFolder(ctx, func(root *os.Root) error {
		var readErr error
		raw, readErr = root.ReadFile(appID + fileSuffix)
		return readErr
	})
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrAppMissing
	}
	return raw, err
}

// Set adds an app to the caller, or replaces the one whose current revision is expected.
func (a *Apps) Set(ctx context.Context, appID string, document Content, expected Expected) error {
	if err := checkAppID(appID); err != nil {
		return err
	}
	if len(document) > appMaxBytes {
		return ErrAppTooLarge
	}
	if _, err := checkApp(appID, document, a.plugins(), a.verbs()); err != nil {
		return err
	}
	dir, err := a.dirOf(ctx)
	if err != nil {
		return err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := os.MkdirAll(dir, dirMode); err != nil {
		return err
	}
	if err := a.inFolder(ctx, func(root *os.Root) error { return checkSlot(root, appID, expected) }); err != nil {
		return err
	}
	if err := atomicfile.Write(filepath.Join(dir, appID+fileSuffix), document, fileMode); err != nil {
		return err
	}
	a.invalidate()
	return nil
}

func checkSlot(root *os.Root, appID string, expected Expected) error {
	current, err := readApp(root, appID)
	if err != nil {
		return err
	}
	switch {
	case current != nil && !expected.Given:
		return ErrAppExists
	case current != nil && expected.refuses(current):
		return ErrAppStale
	case current != nil:
		return nil
	case expected.Given:
		return ErrAppMissing
	}
	stored, err := appsIn(root)
	if err != nil {
		return err
	}
	if len(stored) >= appMaxCount {
		return ErrAppLimit
	}
	return nil
}

// Delete removes one app of the caller, unless it changed since the expected revision.
func (a *Apps) Delete(ctx context.Context, appID string, expected Expected) error {
	if err := checkAppID(appID); err != nil {
		return err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	err := a.inFolder(ctx, func(root *os.Root) error {
		current, readErr := readApp(root, appID)
		if readErr != nil {
			return readErr
		}
		if current == nil {
			return ErrAppMissing
		}
		if expected.refuses(current) {
			return ErrAppStale
		}
		return root.Remove(appID + fileSuffix)
	})
	if errors.Is(err, fs.ErrNotExist) {
		return ErrAppMissing
	}
	if err != nil {
		return err
	}
	a.invalidate()
	return nil
}

func (a *Apps) served(ctx context.Context) []drawn {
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
		a.log.Warn("user apps left out", "err", err)
		return nil
	}
	served = a.check(stored)
	a.remember(dir, version, served)
	return served
}

func (a *Apps) check(stored []storedApp) []drawn {
	plugins, verbs := a.plugins(), a.verbs()
	served := []drawn{}
	for _, app := range stored {
		entry, err := checkApp(app.id, app.raw, plugins, verbs)
		if err != nil {
			a.log.Warn("user app left out", "app", app.id, "err", err)
			continue
		}
		served = append(served, entry)
	}
	return served
}

func (a *Apps) cached(dir string) ([]drawn, uint64, bool) {
	a.cacheMu.Lock()
	defer a.cacheMu.Unlock()
	served, found := a.views[dir]
	return served, a.version, found
}

func (a *Apps) remember(dir string, version uint64, served []drawn) {
	a.cacheMu.Lock()
	defer a.cacheMu.Unlock()
	if version == a.version {
		a.views[dir] = served
	}
}

func (a *Apps) invalidate() {
	a.cacheMu.Lock()
	defer a.cacheMu.Unlock()
	a.version++
	clear(a.views)
}

func (a *Apps) stored(ctx context.Context) ([]storedApp, error) {
	var stored []storedApp
	err := a.inFolder(ctx, func(root *os.Root) error {
		var readErr error
		stored, readErr = appsIn(root)
		return readErr
	})
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return stored, err
}

func appsIn(root *os.Root) ([]storedApp, error) {
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return nil, err
	}
	var stored []storedApp
	for _, entry := range entries {
		appID, named := strings.CutSuffix(entry.Name(), fileSuffix)
		if !named || entry.IsDir() || checkAppID(appID) != nil {
			continue
		}
		raw, readErr := root.ReadFile(entry.Name())
		if readErr != nil {
			return nil, readErr
		}
		stored = append(stored, storedApp{id: appID, raw: raw})
	}
	return stored, nil
}

func (a *Apps) inFolder(ctx context.Context, use func(*os.Root) error) error {
	dir, err := a.dirOf(ctx)
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	return errors.Join(use(root), root.Close())
}

func (a *Apps) dirOf(ctx context.Context) (string, error) {
	person := a.person(ctx)
	if person == "" {
		return "", ErrAppNoPerson
	}
	return filepath.Join(a.dir, hex.EncodeToString([]byte(person))), nil
}

func readApp(root *os.Root, appID string) (Content, error) {
	raw, err := root.ReadFile(appID + fileSuffix)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return raw, err
}
