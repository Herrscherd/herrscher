package host

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sync"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/protocol"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/atomicfile"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	uiFamily          = "ui"
	uiPrefsGroup      = "prefs"
	uiProfileParam    = "profile"
	uiProfilesDir     = "interface"
	uiProfileMaxBytes = 256 << 10
	uiProfileFileMode = 0o600
	uiProfileDirMode  = 0o700
	uiProfileSuffix   = ".json"
	uiCatalogMaxBytes = 256 << 10
)

var (
	errUIProfileTooLarge = errors.New("the interface profile is larger than 256 KiB")
	errUIProfileNotJSON  = errors.New("the interface profile is not a JSON value")
	errUIProfileNoPerson = errors.New("this caller is linked to no person, so it has no interface profile: link it with `person link`")
)

func uiVerbs(reg *cli.Registry, plugins func() []contracts.Plugin, hostedConnectors func() []string, store *state.State, stateDir string, operator func() i18n.Language, log *slog.Logger) []contracts.Cmd {
	profiles := newUIProfiles(filepath.Join(stateDir, uiProfilesDir), store)
	served := sync.OnceValue(func() []uiServed {
		owners := verbOwners{contributed: reg.Contributed, hostedConnectors: hostedConnectors()}
		return uiServedBy(reg.Commands(), owners, plugins(), log)
	})
	return []contracts.Cmd{
		uiContributionsVerb(served),
		uiCatalogVerb(served, operator, log),
		contracts.New(uiFamily, uiPrefsGroup, "get").Help(clitext.CmdHelpUIPrefsGet).Reads().Do(profiles.get),
		contracts.New(uiFamily, uiPrefsGroup, "set").Help(clitext.CmdHelpUIPrefsSet).ValueParam(uiProfileParam, clitext.CmdParamUIProfile, true).Do(profiles.set),
		contracts.New(uiFamily, uiPrefsGroup, "reset").Help(clitext.CmdHelpUIPrefsReset).Do(profiles.reset),
	}
}

func uiContributionsVerb(served func() []uiServed) contracts.Cmd {
	contributions := sync.OnceValues(func() ([]byte, error) {
		return json.Marshal(uiBundlesOf(served()))
	})
	return contracts.New(uiFamily, "contributions").
		Help(clitext.CmdHelpUIContributions).
		Reads().
		Do(func(context.Context, contracts.Input) (contracts.Result, error) {
			raw, err := contributions()
			return contracts.DataResult(string(raw)), err
		})
}

func uiCatalogVerb(served func() []uiServed, operator func() i18n.Language, log *slog.Logger) contracts.Cmd {
	catalogs := newUICatalogs(func(lang i18n.Language) ([]byte, error) {
		return json.Marshal(uiCatalogOf(served(), lang, log))
	})
	return contracts.New(uiFamily, "catalog").
		Help(clitext.CmdHelpUICatalog).
		Reads().
		Do(func(ctx context.Context, _ contracts.Input) (contracts.Result, error) {
			raw, err := catalogs.of(clitext.CallerLanguage(ctx, operator))
			return contracts.DataResult(string(raw)), err
		})
}

type verbOwners struct {
	contributed      func([]string) bool
	hostedConnectors []string
}

type uiServed struct {
	plugin *contracts.Plugin
	bundle contracts.UIBundle
}

func uiServedBy(cmds []contracts.Cmd, owners verbOwners, plugins []contracts.Plugin, log *slog.Logger) []uiServed {
	verbs := owners.verbs(cmds, plugins)
	served := []uiServed{}
	for index := range plugins {
		plugin := &plugins[index]
		if plugin.UI == nil {
			continue
		}
		bundle, err := contracts.LoadUI(plugin)
		if err == nil {
			err = bundle.CheckVerbs(verbs)
		}
		if err != nil {
			log.Warn("plugin interface left out", "plugin", plugin.Manifest.Kind, "err", err)
			continue
		}
		served = append(served, uiServed{plugin: plugin, bundle: bundle})
	}
	return served
}

func uiBundlesOf(served []uiServed) protocol.UIContributions {
	bundles := protocol.UIContributions{}
	for index := range served {
		bundles = append(bundles, served[index].bundle)
	}
	return bundles
}

func uiCatalogOf(served []uiServed, lang i18n.Language, log *slog.Logger) protocol.UICatalog {
	catalog := protocol.UICatalog{}
	for index := range served {
		entry := served[index]
		size, err := uiCatalogSize(entry.plugin.Catalog)
		if err != nil {
			log.Warn("plugin catalog left out", "plugin", entry.bundle.Kind, "err", err)
			continue
		}
		if size > uiCatalogMaxBytes {
			log.Warn("plugin catalog left out", "plugin", entry.bundle.Kind, "size", size, "limit", uiCatalogMaxBytes)
			continue
		}
		bundle, err := uiBundleOf(entry.bundle.Kind, entry.plugin.Catalog, lang)
		if errors.Is(err, i18n.ErrMessageWithoutOther) && lang != i18n.English {
			log.Warn("plugin catalog answered in English", "plugin", entry.bundle.Kind, "language", lang.String(), "err", err)
			bundle, err = uiBundleOf(entry.bundle.Kind, entry.plugin.Catalog, i18n.English)
		}
		if err != nil {
			log.Warn("plugin catalog left out", "plugin", entry.bundle.Kind, "err", err)
			continue
		}
		catalog = append(catalog, bundle)
	}
	return catalog
}

func uiBundleOf(kind string, source fs.FS, lang i18n.Language) (protocol.UICatalogBundle, error) {
	english, err := i18n.Messages(i18n.English, source)
	if err != nil {
		return protocol.UICatalogBundle{}, err
	}
	requested, err := i18n.Messages(lang, source)
	if err != nil {
		return protocol.UICatalogBundle{}, err
	}
	served := lang
	if len(requested) == 0 {
		served = i18n.English
	}
	messages := make(map[string]protocol.UIMessage, len(english))
	for messageID, fallback := range english {
		text := fallback
		if localized, found := requested[messageID]; found {
			text = localized
		}
		messages[messageID] = uiMessageOf(text)
	}
	return protocol.UICatalogBundle{Kind: kind, Language: served.String(), Messages: messages}, nil
}

func uiMessageOf(plurals i18n.Plurals) protocol.UIMessage {
	return protocol.UIMessage{Zero: plurals.Zero, One: plurals.One, Two: plurals.Two, Few: plurals.Few, Many: plurals.Many, Other: plurals.Other}
}

func uiCatalogSize(source fs.FS) (int64, error) {
	if source == nil {
		return 0, nil
	}
	var size int64
	err := fs.WalkDir(source, ".", func(_ string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		size += info.Size()
		return nil
	})
	return size, err
}

type uiCatalogs struct {
	build func(i18n.Language) ([]byte, error)
	mu    sync.Mutex
	done  map[i18n.Language]func() ([]byte, error)
}

func newUICatalogs(build func(i18n.Language) ([]byte, error)) *uiCatalogs {
	return &uiCatalogs{build: build, done: make(map[i18n.Language]func() ([]byte, error))}
}

func (c *uiCatalogs) of(lang i18n.Language) ([]byte, error) {
	c.mu.Lock()
	once, found := c.done[lang]
	if !found {
		once = sync.OnceValues(func() ([]byte, error) { return c.build(lang) })
		c.done[lang] = once
	}
	c.mu.Unlock()
	return once()
}

func (o verbOwners) verbs(cmds []contracts.Cmd, plugins []contracts.Plugin) []contracts.UIVerb {
	verbs := make([]contracts.UIVerb, 0, len(cmds))
	for index := range cmds {
		verbs = append(verbs, contracts.UIVerb{
			Path:     cmds[index].Path,
			Owner:    o.ownerOf(cmds[index].Path, plugins),
			Reach:    cmds[index].UIReach,
			ReadOnly: cmds[index].ReadOnly,
		})
	}
	return verbs
}

func (o verbOwners) ownerOf(path []string, plugins []contracts.Plugin) string {
	for index := range plugins {
		if o.owns(&plugins[index], path) {
			return plugins[index].Manifest.Kind
		}
	}
	return ""
}

func (o verbOwners) owns(plugin *contracts.Plugin, path []string) bool {
	family := familyOf(path)
	if plugin.Connector != nil && family == plugin.Connector.Family() && slices.Contains(o.hostedConnectors, family) {
		return true
	}
	return family == plugin.Manifest.Kind && o.contributed(path)
}

func familyOf(path []string) string {
	if len(path) == 0 {
		return ""
	}
	return path[0]
}

type uiProfiles struct {
	dir   string
	store *state.State
}

func newUIProfiles(dir string, store *state.State) uiProfiles {
	logCleanup(atomicfile.SweepDir(dir, uiProfileSuffix))
	return uiProfiles{dir: dir, store: store}
}

func (p uiProfiles) get(ctx context.Context, _ contracts.Input) (contracts.Result, error) {
	path, err := p.pathOf(ctx)
	if err != nil {
		return contracts.Result{}, err
	}
	raw, err := os.ReadFile(filepath.Clean(path))
	if errors.Is(err, fs.ErrNotExist) {
		return contracts.Result{}, nil
	}
	return contracts.DataResult(string(raw)), err
}

func (p uiProfiles) set(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	profile := []byte(input.Get(uiProfileParam))
	switch {
	case len(profile) > uiProfileMaxBytes:
		return contracts.Result{}, errUIProfileTooLarge
	case !json.Valid(profile):
		return contracts.Result{}, errUIProfileNotJSON
	}
	path, err := p.pathOf(ctx)
	if err != nil {
		return contracts.Result{}, err
	}
	if err := os.MkdirAll(p.dir, uiProfileDirMode); err != nil {
		return contracts.Result{}, err
	}
	return contracts.Result{}, atomicfile.Write(path, profile, uiProfileFileMode)
}

func (p uiProfiles) reset(ctx context.Context, _ contracts.Input) (contracts.Result, error) {
	path, err := p.pathOf(ctx)
	if err != nil {
		return contracts.Result{}, err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return contracts.Result{}, err
	}
	return contracts.Result{}, nil
}

func (p uiProfiles) pathOf(ctx context.Context) (string, error) {
	person := uiPersonOf(p.store, principalOf(ctx))
	if person == "" {
		return "", errUIProfileNoPerson
	}
	return filepath.Join(p.dir, hex.EncodeToString([]byte(person))+uiProfileSuffix), nil
}

func uiPersonOf(store *state.State, principal authz.Principal) string {
	if principal.ID != authz.LocalPrincipal {
		return personOf(store, principal)
	}
	if store != nil {
		if person, linked := store.PersonOf(authz.LocalPrincipal); linked {
			return person
		}
	}
	return state.LocalPersonID
}
