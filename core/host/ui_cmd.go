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
	"sync"

	contracts "github.com/Herrscherd/herrscher-contracts"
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
)

var (
	errUIProfileTooLarge = errors.New("the interface profile is larger than 256 KiB")
	errUIProfileNotJSON  = errors.New("the interface profile is not a JSON value")
	errUIProfileNoPerson = errors.New("this caller is linked to no person, so it has no interface profile: link it with `person link`")
)

func uiVerbs(reg *cli.Registry, plugins func() []contracts.Plugin, store *state.State, stateDir string, log *slog.Logger) []contracts.Cmd {
	profiles := newUIProfiles(filepath.Join(stateDir, uiProfilesDir), store)
	return []contracts.Cmd{
		uiContributionsVerb(reg, plugins, log),
		contracts.New(uiFamily, uiPrefsGroup, "get").Help(clitext.CmdHelpUIPrefsGet).Reads().Do(profiles.get),
		contracts.New(uiFamily, uiPrefsGroup, "set").Help(clitext.CmdHelpUIPrefsSet).ValueParam(uiProfileParam, clitext.CmdParamUIProfile, true).Do(profiles.set),
		contracts.New(uiFamily, uiPrefsGroup, "reset").Help(clitext.CmdHelpUIPrefsReset).Do(profiles.reset),
	}
}

func uiContributionsVerb(reg *cli.Registry, plugins func() []contracts.Plugin, log *slog.Logger) contracts.Cmd {
	contributions := sync.OnceValues(func() ([]byte, error) {
		return json.Marshal(uiContributionsOf(reg.Commands(), plugins(), log))
	})
	return contracts.New(uiFamily, "contributions").
		Help(clitext.CmdHelpUIContributions).
		Reads().
		Do(func(context.Context, contracts.Input) (contracts.Result, error) {
			raw, err := contributions()
			return contracts.DataResult(string(raw)), err
		})
}

func uiContributionsOf(cmds []contracts.Cmd, plugins []contracts.Plugin, log *slog.Logger) protocol.UIContributions {
	kinds := make(map[string]bool, len(plugins))
	for index := range plugins {
		kinds[plugins[index].Manifest.Kind] = true
	}
	var shared []contracts.Cmd
	for index := range cmds {
		if !kinds[familyOf(cmds[index].Path)] {
			shared = append(shared, cmds[index])
		}
	}
	bundles := protocol.UIContributions{}
	for index := range plugins {
		plugin := &plugins[index]
		if plugin.UI == nil {
			continue
		}
		bundle, err := contracts.LoadUI(plugin)
		if err == nil {
			err = bundle.CheckVerbs(commandsOf(cmds, plugin.Manifest.Kind), shared)
		}
		if err != nil {
			log.Warn("plugin interface left out", "plugin", plugin.Manifest.Kind, "err", err)
			continue
		}
		bundles = append(bundles, bundle)
	}
	return bundles
}

func commandsOf(cmds []contracts.Cmd, kind string) []contracts.Cmd {
	var own []contracts.Cmd
	for index := range cmds {
		if familyOf(cmds[index].Path) == kind {
			own = append(own, cmds[index])
		}
	}
	return own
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
