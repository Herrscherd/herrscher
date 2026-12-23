package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/host"
	"github.com/Herrscherd/herrscher/core/language"
)

func TestRunRegistryVerbRefusesAConfigThatIsNotJSONInBothLanguages(t *testing.T) {
	cases := map[string][]string{
		"en": {"load config"},
		"fr": {"chargement de la configuration impossible"},
	}
	for lang, want := range cases {
		t.Run(lang, func(t *testing.T) {
			text := refusedEntryOutput(t, lang, func() error {
				return runRegistryVerb(context.Background(), testRuntime(t), clitext.NewMessages(), host.NewMessages(), "status", nil)
			})
			requireFragments(t, lang, text, want)
		})
	}
}

func TestRunBridgeRefusesAConfigThatIsNotJSONInBothLanguages(t *testing.T) {
	cases := map[string][]string{
		"en": {"load config"},
		"fr": {"chargement de la configuration impossible"},
	}
	for lang, want := range cases {
		t.Run(lang, func(t *testing.T) {
			text := refusedEntryOutput(t, lang, func() error {
				return runBridge(context.Background(), clitext.NewMessages(), host.NewMessages(), nil)
			})
			requireFragments(t, lang, text, want)
		})
	}
}

func TestRunBridgeLeavesTheAnnounceKeyInTheEnvironmentWhenItRefusesTheConfig(t *testing.T) {
	const secret = "a-long-enough-announce-secret-value-0123456789"
	t.Setenv("HERRSCHER_ANNOUNCE_KEY", secret)
	refusedEntryOutput(t, "en", func() error {
		return runBridge(context.Background(), clitext.NewMessages(), host.NewMessages(), nil)
	})
	got, ok := os.LookupEnv("HERRSCHER_ANNOUNCE_KEY")
	if !ok || got != secret {
		t.Fatalf("a refused config entry consumed the announce key: set=%v value=%q", ok, got)
	}
}

func TestARegistryVerbAnswersInTheClientLanguage(t *testing.T) {
	t.Setenv("HERRSCHER_STATE_DIR", t.TempDir())
	fillRequiredSettings(t)
	t.Setenv("HERRSCHER_MODELS_DISCOVER", "off")
	want := map[i18n.Language]string{i18n.English: "no model", i18n.French: "aucun modèle"}
	for lang, fragment := range want {
		t.Run(lang.String(), func(t *testing.T) {
			reg, err := newOperatorRegistry(context.Background(), testRuntime(t), clitext.NewMessages(), host.NewMessages(), config.Config{}, lang, false)
			if err != nil {
				t.Fatal(err)
			}
			answer, err := reg.Dispatch(context.Background(), []string{"models", "list"})
			if err != nil {
				t.Fatal(err)
			}
			text, err := cli.Render(clitext.NewMessages(), answer, nil, false, lang)
			if err != nil || !strings.Contains(text, fragment) {
				t.Fatalf("models list = %q (%v), want %q", text, err, fragment)
			}
		})
	}
}

func fillRequiredSettings(t *testing.T) {
	t.Helper()
	memories := contracts.Default.Memories()
	for index := range memories {
		settings := memories[index].Manifest.Config
		for position := range settings {
			if setting := &settings[position]; setting.Required && setting.Env != "" {
				t.Setenv(setting.Env, t.TempDir())
			}
		}
	}
}

func refusedEntryOutput(t *testing.T, lang string, enter func() error) string {
	t.Helper()
	stateDir := t.TempDir()
	t.Setenv("HERRSCHER_STATE_DIR", stateDir)
	t.Setenv(language.EnvVar, lang)
	if err := os.WriteFile(filepath.Join(stateDir, "config.json"), []byte(`{"contextDelta": {"enabled": true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	err := enter()
	if err == nil {
		t.Fatal("the entry accepted a config.json that is not JSON")
	}
	var stderr bytes.Buffer
	if code := reportErrorTo(clitext.NewMessages(), &stderr, err); code != 1 {
		t.Fatalf("reportErrorTo code = %d, want 1", code)
	}
	return stderr.String()
}
