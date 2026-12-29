package manage

import (
	"os"
	"path/filepath"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
)

func TestMain(m *testing.M) {
	if err := os.Setenv(i18n.OperatorLanguageEnv, "en"); err != nil {
		panic(err)
	}
	home, err := os.MkdirTemp("", "manage-test-home-")
	if err != nil {
		panic(err)
	}
	stateDir := filepath.Join(home, "state")
	if err := os.Mkdir(stateDir, 0o700); err != nil {
		panic(err)
	}
	if err := os.Setenv("HERRSCHER_ENV_FILE", filepath.Join(home, "env")); err != nil {
		panic(err)
	}
	if err := os.Setenv("HOME", home); err != nil {
		panic(err)
	}
	if err := os.Setenv("HERRSCHER_STATE_DIR", stateDir); err != nil {
		panic(err)
	}
	plugins := fixturePlugins()
	for index := range plugins {
		contracts.Register(plugins[index])
	}
	code := m.Run()
	if err := os.RemoveAll(home); err != nil {
		panic(err)
	}
	os.Exit(code)
}
