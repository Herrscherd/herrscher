package main

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/host"
	"github.com/Herrscherd/herrscher/core/language"
)

func TestServeRefusesAKeyWrittenInConfigInBothLanguages(t *testing.T) {
	cases := map[string]i18n.Language{"en": i18n.English, "fr": i18n.French}
	for name, lang := range cases {
		t.Run(name, func(t *testing.T) {
			cfg := config.Config{Keys: &config.KeysConfig{Providers: map[string]config.ProviderKeys{
				config.ProviderAnthropic: {Sources: []config.KeySource{{Name: "main", Literal: json.RawMessage(`"sk-live-value"`)}}},
			}}}
			err := serveLegacyStart(t, cfg, lang, t.TempDir())
			requireFragments(t, name, errText(t, err), []string{"anthropic", "herrscher vault set main"})
			if strings.Contains(err.Error(), "sk-live-value") {
				t.Fatalf("refusal shows the key: %v", err)
			}
		})
	}
}

func TestServeRefusesAKeySourceWithRetiredOrigin(t *testing.T) {
	cfg := config.Config{Keys: &config.KeysConfig{Providers: map[string]config.ProviderKeys{
		config.ProviderOpenAI: {Sources: []config.KeySource{{Name: "oa", Vault: "openai-main", KeyCmd: json.RawMessage(`["pass","show","oa"]`)}}},
	}}}
	err := serveLegacyStart(t, cfg, i18n.English, t.TempDir())
	requireFragments(t, "en", errText(t, err), []string{"openai", "herrscher vault set openai-main"})
}

func TestServeRefusesALegacyConnectorSecretsFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "drives"), 0o700); err != nil {
		t.Fatal(err)
	}
	legacy := filepath.Join(dir, "drives", "secrets.json")
	if err := os.WriteFile(legacy, []byte(`{"r2":"legacy-secret"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	err := serveLegacyStart(t, config.Config{}, i18n.English, dir)
	requireFragments(t, "en", errText(t, err), []string{legacy, "herrscher drive remove <name>", "herrscher drive add <name> --kind <kind>"})
}

func TestServeReturnsAnUnreadableStateDirectoryAsItIs(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads a directory without the execute bit")
	}
	dir := t.TempDir()
	if err := os.Chmod(dir, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(dir, 0o700); err != nil {
			t.Error(err)
		}
	})
	err := serveLegacyStart(t, config.Config{}, i18n.English, dir)
	if !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("serveWith = %v, want the permission error as it is", err)
	}
	if strings.Contains(err.Error(), "still in the state directory") {
		t.Fatalf("error %q is the refusal of a legacy file, which the unreadable directory is not", err)
	}
}

const refusalDeadline = 5 * time.Second

func serveLegacyStart(t *testing.T, cfg config.Config, lang i18n.Language, dir string) error {
	t.Helper()
	return refuseStart(t, cfg, lang, []string{"-state", filepath.Join(dir, "state.json")})
}

func refuseStart(t *testing.T, cfg config.Config, lang i18n.Language, args []string) error {
	t.Helper()
	isolateHome(t)
	langs := language.Languages{Operator: lang, Default: lang, Client: lang}
	layout := testRuntime(t)
	ctx, cancel := context.WithTimeout(context.Background(), refusalDeadline)
	t.Cleanup(cancel)
	started := make(chan error, 1)
	go func() {
		started <- serveWith(ctx, layout, clitext.NewMessages(), host.NewMessages(), args, nil, cfg, langs)
	}()
	select {
	case err := <-started:
		return err
	case <-time.After(refusalDeadline):
		t.Fatalf("serveWith started instead of refusing the start within %s", refusalDeadline)
		return nil
	}
}

func isolateHome(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, ".local", "share"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(home, ".local", "state"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
}

func errText(t *testing.T, err error) string {
	t.Helper()
	if err == nil {
		t.Fatal("serveWith started, want a refusal")
	}
	return err.Error()
}
