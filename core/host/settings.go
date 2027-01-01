package host

import (
	"os"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/settings"
	"github.com/Herrscherd/herrscher/core/internal/settings/settingscmd"
	"github.com/Herrscherd/herrscher/core/localized"
	"github.com/Herrscherd/herrscher/core/service"
	"github.com/Herrscherd/herrscher/core/vault"
	"github.com/Herrscherd/herrscher/core/vault/vaultcmd"
)

const envFileVar = "HERRSCHER_ENV_FILE"

var errEnvRequestUnheard = localized.NewSentinel(clitext.HostFaultEnvRequestUnheard, "the daemon cannot reach the session's gateways yet, so nobody would read the request")

type settingsSources struct {
	envFile    func() string
	configFile func() string
	plugins    func() []plugin.Plugin
}

func daemonSettings(configPath string) settingsSources {
	return settingsSources{
		envFile:    daemonEnvFile,
		configFile: func() string { return configPathOr(configPath) },
		plugins:    plugin.Default.Plugins,
	}
}

func mountSettings(reg *cli.Registry, messages *clitext.Messages, lang languageSource, sources settingsSources, line operatorLine, daemon *settings.Daemon) error {
	variables := settings.NewVariables(settings.Places{File: sources.envFile, Vault: vault.DefaultDir})
	return settingscmd.Mount(reg, settingscmd.Needs{
		Messages:  messages,
		Language:  lang,
		Variables: variables,
		Plugins:   settings.NewPlugins(sources.plugins, variables),
		Config:    settings.NewConfig(sources.configFile),
		Daemon:    daemon,
		Vault: func(lang i18n.Language) settingscmd.VaultVoice {
			return vaultcmd.Keeper{Messages: messages, Language: lang}
		},
		AskOperator: envRequestOn(line),
	})
}

func envRequestOn(line operatorLine) func(session, key, reason string) error {
	return func(session, key, reason string) error {
		return line.Ask(session, contracts.Notice{Code: contracts.CodeDaemonEnvRequested, Args: []contracts.Arg{contracts.Text(clitext.ParamKey, key), contracts.Text(clitext.ParamReason, reason)}})
	}
}

func daemonEnvFile() string {
	if explicit := strings.TrimSpace(os.Getenv(envFileVar)); explicit != "" {
		return explicit
	}
	return serviceEnvFileIfPresent()
}

func serviceEnvFileIfPresent() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	path := service.DefaultEnvFile(home)
	if _, statErr := os.Stat(path); statErr != nil {
		return ""
	}
	return path
}

func configPathOr(path string) string {
	if path != "" {
		return path
	}
	return config.DefaultPath()
}

// LoadConfig reads the configuration at path, or the default one when path is empty. A value the daemon does not accept comes back read as its fallback and listed in Ignored; only a file it cannot read safely is an error.
func LoadConfig(messages *clitext.Messages, path string) (config.Config, error) {
	return loadHubConfig(messages, path)
}

func loadHubConfig(messages *clitext.Messages, path string) (config.Config, error) {
	configured, err := config.Load(configPathOr(path))
	if err != nil {
		return config.Config{}, messages.CausedFailure(i18n.English, err, clitext.ServeConfig, nil)
	}
	return configured, nil
}
