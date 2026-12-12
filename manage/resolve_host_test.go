package manage

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestResolveHost(t *testing.T) {
	checkout := hostDir(t, "example.test/acme/beta")
	stateDir := t.TempDir()
	t.Setenv("HERRSCHER_STATE_DIR", stateDir)
	configPath := filepath.Join(stateDir, "config.json")

	cases := []struct {
		name     string
		explicit string
		cwd      string
		config   string
		want     string
		wantErr  error
	}{
		{name: "explicit host wins", explicit: checkout, cwd: t.TempDir(), config: `{}`, want: checkout},
		{name: "explicit host without plugins.go is refused", explicit: t.TempDir(), cwd: t.TempDir(), config: `{}`, wantErr: errNoHostModule},
		{name: "current directory", cwd: checkout, config: `{}`, want: "."},
		{name: "configured source when nothing else matches", cwd: t.TempDir(), config: `{"source": "` + checkout + `"}`, want: checkout},
		{name: "configured source that holds no plugins.go", cwd: t.TempDir(), config: `{"source": "` + t.TempDir() + `"}`, wantErr: errNoHostModule},
		{name: "no host anywhere", cwd: t.TempDir(), config: `{}`, wantErr: errNoHostModule},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.WriteFile(configPath, []byte(tc.config), 0o600); err != nil {
				t.Fatal(err)
			}
			t.Chdir(tc.cwd)
			got, err := resolveHost(clitext.NewMessages(), tc.explicit)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("error = %v, want %v", err, tc.wantErr)
			}
			if got != tc.want {
				t.Fatalf("resolveHost = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestResolveHostWithoutAHostNamesTheConfigFileToEdit(t *testing.T) {
	stateDir := t.TempDir()
	t.Setenv("HERRSCHER_STATE_DIR", stateDir)
	t.Chdir(t.TempDir())

	_, err := resolveHost(clitext.NewMessages(), "")
	if !errors.Is(err, errNoHostModule) {
		t.Fatalf("error = %v, want errNoHostModule", err)
	}
	if configFile := filepath.Join(stateDir, "config.json"); !strings.Contains(err.Error(), configFile) {
		t.Fatalf("error %q must name the config file %q", err, configFile)
	}
}

func TestNoHostHintOffersTheHostFlagBeforeConfigSet(t *testing.T) {
	cases := []struct {
		name, daemon string
		lang         i18n.Language
	}{
		{name: "french", lang: i18n.French, daemon: "démon"},
		{name: "english", lang: i18n.English, daemon: "daemon"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			configFile := filepath.Join(t.TempDir(), "config.json")
			hint := clitext.NewMessages().For(tc.lang).Text(clitext.ManageNoHostModule, clitext.Params{clitext.ParamPath: configFile})
			hostAt := strings.Index(hint, "--host")
			setAt := strings.Index(hint, "config set")
			if hostAt < 0 || setAt < 0 || hostAt > setAt {
				t.Fatalf("hint %q must name --host before the config set command", hint)
			}
			if !strings.Contains(hint, configFile) {
				t.Fatalf("hint %q must name the config file %q to edit", hint, configFile)
			}
			if !strings.Contains(hint, tc.daemon) {
				t.Fatalf("hint %q must say that config set goes through the daemon", hint)
			}
		})
	}
}
