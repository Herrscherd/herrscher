package host

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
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
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/localized"
	"github.com/Herrscherd/herrscher/internal/atomicfile"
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
	uiRevisionParam   = "revision"
	uiIfRevisionParam = "if-revision"
)

var (
	errUIProfileTooLarge      = localized.NewSentinel(clitext.HostFaultUIProfileTooLarge, "the interface profile is larger than 256 KiB")
	errUIProfileNotJSON       = localized.NewSentinel(clitext.HostFaultUIProfileNotJSON, "the interface profile is not a JSON value")
	errUIProfileNoPerson      = localized.NewSentinel(clitext.HostFaultUIProfileNoPerson, "this caller is linked to no person, so it has no interface profile: link it with `person link`")
	errUIProfileRevisionStale = localized.NewSentinel(clitext.HostFaultUIProfileRevisionStale, "the interface profile changed since it was read: read it again, merge your changes, then retry")
	errUICatalog              = localized.NewSentinel(clitext.HostFaultUICatalog, "the plugin catalog is unreadable or larger than 256 KiB")
)

func uiFamilyNode(reg *cli.Registry, plugins func() []contracts.Plugin, hostedConnectors func() []string, store *state.State, stateDir string, operator func() i18n.Language, log *slog.Logger) (contracts.FamilyNode, func() []uiRejection, error) {
	profiles := newUIProfiles(filepath.Join(stateDir, uiProfilesDir), store)
	owners := func() verbOwners {
		return verbOwners{contributed: reg.Contributed, hostedConnectors: hostedConnectors()}
	}
	checked := sync.OnceValues(func() ([]uiServed, []uiRejection) {
		return uiServedBy(reg.Commands(), owners(), plugins(), log)
	})
	served := func() []uiServed {
		kept, _ := checked()
		return kept
	}
	verbs := sync.OnceValue(func() []contracts.UIVerb {
		return owners().verbs(reg.Commands(), plugins())
	})
	apps := newUIApps(filepath.Join(stateDir, uiAppsDir), store, plugins, verbs)
	userServed := func(ctx context.Context) []uiServed {
		if principalOf(ctx).Session != "" {
			return nil
		}
		return apps.served(ctx, log)
	}
	var failures []error
	node := contracts.Family(
		uiName(uiFamily, &failures), contracts.RoleViewer,
		contracts.Leaf(uiName("contributions", &failures), contracts.EffectRead, uiContributionsRun(served, userServed)).
			Sessions(contracts.SessionReads).Stewards(contracts.SessionAll).Help(clitext.CmdHelpUIContributions),
		contracts.Leaf(uiName("catalog", &failures), contracts.EffectRead, uiCatalogRun(served, userServed, operator, log)).
			Sessions(contracts.SessionReads).Stewards(contracts.SessionAll).Help(clitext.CmdHelpUICatalog),
		contracts.Group(
			uiName(uiPrefsGroup, &failures),
			contracts.Leaf(uiName("get", &failures), contracts.EffectRead, profiles.get).Help(clitext.CmdHelpUIPrefsGet).Param(uiRevisionParam, clitext.CmdParamUIRevision, false),
			contracts.Leaf(uiName("set", &failures), contracts.EffectWrite, profiles.set).Role(contracts.RoleMember).Access(uiResource).Help(clitext.CmdHelpUIPrefsSet).ValueParam(uiProfileParam, clitext.CmdParamUIProfile, true).ValueParam(uiIfRevisionParam, clitext.CmdParamUIIfRevision, false),
			contracts.Leaf(uiName("reset", &failures), contracts.EffectWrite, profiles.reset).Role(contracts.RoleMember).Access(uiResource).Help(clitext.CmdHelpUIPrefsReset).ValueParam(uiIfRevisionParam, clitext.CmdParamUIResetIfRevision, false),
		),
		contracts.Group(
			uiName(uiAppsGroup, &failures),
			contracts.Leaf(uiName("list", &failures), contracts.EffectRead, apps.list(log)).Help(clitext.CmdHelpUIAppsList),
			contracts.Leaf(uiName("get", &failures), contracts.EffectRead, apps.get).Help(clitext.CmdHelpUIAppsGet).ValueParam(uiAppIDParam, clitext.CmdParamUIAppID, true),
			contracts.Leaf(uiName("set", &failures), contracts.EffectWrite, apps.set).Role(contracts.RoleMember).Access(uiResource).Help(clitext.CmdHelpUIAppsSet).ValueParam(uiAppIDParam, clitext.CmdParamUIAppID, true).ValueParam(uiAppDocParam, clitext.CmdParamUIAppDoc, true).ValueParam(uiIfRevisionParam, clitext.CmdParamUIIfRevision, false),
			contracts.Leaf(uiName("delete", &failures), contracts.EffectWrite, apps.delete).Role(contracts.RoleMember).Access(uiResource).Help(clitext.CmdHelpUIAppsDelete).ValueParam(uiAppIDParam, clitext.CmdParamUIAppID, true).ValueParam(uiIfRevisionParam, clitext.CmdParamUIIfRevision, false),
		),
	).Sessions(contracts.SessionNever).Stewards(contracts.SessionNever)
	if len(failures) > 0 {
		return contracts.FamilyNode{}, nil, errors.Join(failures...)
	}
	rejected := func() []uiRejection {
		_, left := checked()
		return left
	}
	return node, rejected, nil
}

const uiResource = contracts.Resource(uiFamily)

func uiName(text string, failures *[]error) contracts.Name {
	name, err := contracts.ParseName(text)
	if err != nil {
		*failures = append(*failures, err)
	}
	return name
}

func uiContributionsRun(served func() []uiServed, userApps func(context.Context) []uiServed) func(context.Context, contracts.Input) (contracts.Result, error) {
	pluginBundles := sync.OnceValue(func() protocol.UIContributions {
		return uiBundlesOf(served())
	})
	return func(ctx context.Context, _ contracts.Input) (contracts.Result, error) {
		raw, err := json.Marshal(slices.Concat(pluginBundles(), uiBundlesOf(userApps(ctx))))
		if err != nil {
			return contracts.Result{}, err
		}
		return contracts.DataResult(string(raw)), nil
	}
}

func uiCatalogRun(served func() []uiServed, userApps func(context.Context) []uiServed, operator func() i18n.Language, log *slog.Logger) func(context.Context, contracts.Input) (contracts.Result, error) {
	catalogs := newUICatalogs(func(lang i18n.Language) protocol.UICatalog {
		return uiCatalogOf(served(), lang, log)
	})
	return func(ctx context.Context, _ contracts.Input) (contracts.Result, error) {
		lang := clitext.CallerLanguage(ctx, operator)
		raw, err := json.Marshal(slices.Concat(catalogs.of(lang), uiCatalogOf(userApps(ctx), lang, log)))
		if err != nil {
			return contracts.Result{}, err
		}
		return contracts.DataResult(string(raw)), nil
	}
}

type verbOwners struct {
	contributed      func([]string) bool
	hostedConnectors []string
}

type uiServed struct {
	plugin *contracts.Plugin
	bundle contracts.UIBundle
}

type uiRejection struct {
	kind string
	code contracts.Code
}

func uiServedBy(cmds []contracts.Cmd, owners verbOwners, plugins []contracts.Plugin, log *slog.Logger) ([]uiServed, []uiRejection) {
	verbs := owners.verbs(cmds, plugins)
	served := []uiServed{}
	var rejected []uiRejection
	for index := range plugins {
		plugin := &plugins[index]
		if plugin.UI == nil {
			continue
		}
		err := checkUICatalog(plugin.Catalog)
		var bundle contracts.UIBundle
		if err == nil {
			bundle, err = contracts.LoadUI(plugin)
		}
		if err == nil {
			err = bundle.CheckVerbs(verbs)
		}
		if err != nil {
			log.Warn("plugin interface left out", "plugin", plugin.Manifest.Kind, "err", err)
			rejected = append(rejected, uiRejection{kind: plugin.Manifest.Kind, code: uiRejectionCode(err)})
			continue
		}
		served = append(served, uiServed{plugin: plugin, bundle: bundle})
	}
	return served, rejected
}

func uiRejectionCode(err error) contracts.Code {
	switch {
	case errors.Is(err, contracts.ErrUIIcon), errors.Is(err, contracts.ErrUIIconFile):
		return contracts.CodeHealthInterfaceIcon
	case errors.Is(err, contracts.ErrUIText):
		return contracts.CodeHealthInterfaceText
	case errors.Is(err, errUICatalog):
		return contracts.CodeHealthInterfaceCatalog
	case errors.Is(err, contracts.ErrUIVerb), errors.Is(err, contracts.ErrUIWrite), errors.Is(err, contracts.ErrUIReach):
		return contracts.CodeHealthInterfaceVerb
	}
	return contracts.CodeHealthInterfaceDeclaration
}

func checkUICatalog(source fs.FS) error {
	size, err := uiCatalogSize(source)
	if err != nil {
		return fmt.Errorf("%w: %w", errUICatalog, err)
	}
	if size > uiCatalogMaxBytes {
		return fmt.Errorf("%w: %d", errUICatalog, size)
	}
	if _, err := i18n.Messages(i18n.English, source); err != nil {
		return fmt.Errorf("%w: %w", errUICatalog, err)
	}
	return nil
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
		if translated, found := requested[messageID]; found {
			text = translated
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
	build func(i18n.Language) protocol.UICatalog
	mu    sync.Mutex
	done  map[i18n.Language]func() protocol.UICatalog
}

func newUICatalogs(build func(i18n.Language) protocol.UICatalog) *uiCatalogs {
	return &uiCatalogs{build: build, done: make(map[i18n.Language]func() protocol.UICatalog)}
}

func (c *uiCatalogs) of(lang i18n.Language) protocol.UICatalog {
	c.mu.Lock()
	once, found := c.done[lang]
	if !found {
		once = sync.OnceValue(func() protocol.UICatalog { return c.build(lang) })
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
	mu    sync.Mutex
}

type uiProfileRead struct {
	Revision   string          `json:"revision"`
	Profile    json.RawMessage `json:"profile"`
	Unreadable bool            `json:"unreadable,omitempty"`
}

func newUIProfiles(dir string, store *state.State) *uiProfiles {
	logCleanup(sweepDirStaging(dir, uiProfileSuffix))
	return &uiProfiles{dir: dir, store: store}
}

func (p *uiProfiles) get(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	path, err := p.pathOf(ctx)
	if err != nil {
		return contracts.Result{}, err
	}
	raw, err := readUIProfile(path)
	if err != nil {
		return contracts.Result{}, err
	}
	if !input.Bool(uiRevisionParam) {
		return contracts.DataResult(string(raw)), nil
	}
	envelope, err := json.Marshal(uiProfileRead{Revision: uiRevisionOf(raw), Profile: uiProfileJSON(raw), Unreadable: uiUnreadable(raw)})
	if err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(string(envelope)), nil
}

func (p *uiProfiles) set(ctx context.Context, input contracts.Input) (contracts.Result, error) {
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
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := checkUIRevision(path, input); err != nil {
		return contracts.Result{}, err
	}
	if err := atomicfile.Write(path, profile, uiProfileFileMode); err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(uiRevisionOf(profile)), nil
}

func (p *uiProfiles) reset(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	path, err := p.pathOf(ctx)
	if err != nil {
		return contracts.Result{}, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := checkUIRevision(path, input); err != nil {
		return contracts.Result{}, err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return contracts.Result{}, err
	}
	return contracts.Result{}, nil
}

func readUIProfile(path string) ([]byte, error) {
	raw, err := os.ReadFile(filepath.Clean(path))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return raw, err
}

func uiRevisionOf(profile []byte) string {
	sum := sha256.Sum256(profile)
	return hex.EncodeToString(sum[:])
}

func uiProfileJSON(raw []byte) json.RawMessage {
	if !json.Valid(raw) {
		return nil
	}
	return raw
}

func uiUnreadable(raw []byte) bool {
	return len(raw) > 0 && !json.Valid(raw)
}

func checkUIRevision(path string, input contracts.Input) error {
	expected, guarded := input.Lookup(uiIfRevisionParam)
	if !guarded {
		return nil
	}
	current, err := readUIProfile(path)
	if err != nil {
		return err
	}
	if uiRevisionOf(current) != expected {
		return errUIProfileRevisionStale
	}
	return nil
}

func (p *uiProfiles) pathOf(ctx context.Context) (string, error) {
	person := uiPersonOf(p.store, principalOf(ctx))
	if person == "" {
		return "", errUIProfileNoPerson
	}
	return filepath.Join(p.dir, hex.EncodeToString([]byte(person))+uiProfileSuffix), nil
}

func uiPersonOf(store *state.State, principal authz.Principal) string {
	if store == nil {
		return ""
	}
	actor, err := actorOfPrincipal(store, principal)
	if err != nil {
		return ""
	}
	return actor.Person
}
