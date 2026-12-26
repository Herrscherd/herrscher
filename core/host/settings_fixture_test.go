package host

import (
	"path/filepath"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/settings"
)

const (
	nsEnv      = "env"
	nsConfig   = "config"
	nsSettings = "settings"
)

func mountSettingsAt(t *testing.T, reg *cli.Registry, file string, notices *noticeSlot, plugins ...contracts.Plugin) {
	t.Helper()
	at := func() string { return file }
	sources := settingsSources{envFile: at, configFile: at, plugins: func() []contracts.Plugin { return plugins }}
	if err := mountSettings(reg, clitext.NewMessages(), fixedLanguage(i18n.English), sources, notices, settings.NewDaemon(settings.DaemonNeeds{})); err != nil {
		t.Fatalf("the settings commands refused to mount: %v", err)
	}
}

func useEnvState(t *testing.T) string {
	t.Helper()
	stateDir := t.TempDir()
	t.Setenv("HERRSCHER_STATE_DIR", stateDir)
	return filepath.Join(stateDir, "herrscher.env")
}

func readEnv(t *testing.T, file string, operands ...string) (string, error) {
	t.Helper()
	reg := cli.NewRegistry(clitext.NewMessages())
	mountSettingsAt(t, reg, file, &noticeSlot{})
	result, err := reg.Dispatch(t.Context(), append([]string{nsEnv, "get"}, operands...))
	if err != nil {
		return "", err
	}
	text, _ := renderedOK(result, false)
	return text, nil
}
