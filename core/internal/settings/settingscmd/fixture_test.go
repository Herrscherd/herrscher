package settingscmd

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/settings"
	"github.com/Herrscherd/herrscher/core/vault"
)

const (
	envSecretValue      = "sk-env-secret-sentinel-5e1d"
	settingsSecretValue = "s3cret-settings-value"
)

var errUnheard = errors.New("nobody reads the request")

type plainVoice struct{}

func (plainVoice) Reply(key clitext.Key, _ clitext.Params, _ vault.KeyHome) (string, error) {
	return string(key), nil
}

func (plainVoice) Failure(err error) error { return err }

type choices struct {
	kind   string
	unseen error
	unkept error
}

func (c *choices) Kind(context.Context, string) (string, error) { return c.kind, c.unseen }

func (c *choices) ChannelRef(channel string) string { return "#" + channel }

func (c *choices) HomeKinds() []string { return []string{"category", "forum"} }

func (c *choices) RecordHome(string, string) error { return c.unkept }

func (c *choices) RecordSource(string) error { return c.unkept }

func (c *choices) RecordLanguage(string) error { return c.unkept }

type rig struct {
	registry *cli.Registry
	chosen   *choices
	spoken   i18n.Language
	asked    []string
	unheard  error
}

func newRig(t *testing.T, path string, plugins []plugin.Plugin) *rig {
	t.Helper()
	built := &rig{registry: cli.NewRegistry(clitext.NewMessages()), chosen: &choices{}, spoken: i18n.English}
	file := func() string { return path }
	variables := settings.NewVariables(settings.Places{File: file, Vault: vault.DefaultDir})
	needs := Needs{
		Messages:  clitext.NewMessages(),
		Language:  func() i18n.Language { return built.spoken },
		Variables: variables,
		Plugins:   settings.NewPlugins(func() []plugin.Plugin { return plugins }, variables),
		Config:    settings.NewConfig(file),
		Daemon: settings.NewDaemon(settings.DaemonNeeds{
			Channels: built.chosen,
			Ledger:   built.chosen,
			Speak:    func(lang i18n.Language) { built.spoken = lang },
		}),
		Vault: func(i18n.Language) VaultVoice { return plainVoice{} },
		AskOperator: func(session, key, reason string) error {
			built.asked = []string{session, key, reason}
			return built.unheard
		},
	}
	if err := Mount(built.registry, needs); err != nil {
		t.Fatalf("Mount: %v", err)
	}
	return built
}

func (r *rig) run(ctx context.Context, argv ...string) (string, error) {
	result, err := r.registry.Dispatch(ctx, argv)
	if err != nil {
		return "", err
	}
	return cli.Render(clitext.NewMessages(), result, nil, false, i18n.English)
}

func runVerb(ctx context.Context, t *testing.T, built *rig, path []string, args map[string]string) (string, error) {
	t.Helper()
	result, err := built.registry.Run(ctx, path, command.Input{Args: args})
	if err != nil {
		return "", err
	}
	return cli.Render(clitext.NewMessages(), result, nil, false, i18n.English)
}

func runEnvVerb(t *testing.T, path, verb string, args map[string]string) (string, error) {
	t.Helper()
	return runVerb(t.Context(), t, newRig(t, path, nil), []string{familyEnv, verb}, args)
}

func runSettingsVerb(ctx context.Context, t *testing.T, path, verb string, plugins []plugin.Plugin, args map[string]string) (string, error) {
	t.Helper()
	return runVerb(ctx, t, newRig(t, path, plugins), []string{familySettings, verb}, args)
}

func useEnvState(t *testing.T) (string, string) {
	t.Helper()
	stateDir := t.TempDir()
	t.Setenv("HERRSCHER_STATE_DIR", stateDir)
	return stateDir, filepath.Join(stateDir, "herrscher.env")
}

func settingsFixture() []plugin.Plugin {
	return []plugin.Plugin{{Manifest: contracts.Manifest{
		Kind: "fixture",
		Config: []contracts.Setting{
			{Key: "port", Env: "HERRSCHER_FIXTURE_PORT", Kind: contracts.SettingNumber, Default: "8080"},
			{Key: "name", Env: "HERRSCHER_FIXTURE_NAME", Default: "herrscher"},
			{Key: "token", Env: "FIXTURE_TOKEN", Kind: contracts.SettingSecret, Default: "not-shown"},
			{Key: "orphan"},
			{Key: "apitoken", Env: "FIXTURE_API_TOKEN"},
		},
	}}}
}
