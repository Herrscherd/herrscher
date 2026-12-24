package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/host"
	"github.com/Herrscherd/herrscher/core/language"
)

func TestRunServeRefusesAConfigThatIsNotJSONInBothLanguages(t *testing.T) {
	cases := map[string][]string{
		"en": {"load config"},
		"fr": {"chargement de la configuration impossible"},
	}
	for lang, want := range cases {
		t.Run(lang, func(t *testing.T) {
			text := refusedServeOutput(t, lang)
			requireFragments(t, lang, text, want)
		})
	}
}

func refusedServeOutput(t *testing.T, lang string) string {
	t.Helper()
	t.Setenv("HERRSCHER_STATE_DIR", t.TempDir())
	t.Setenv(language.EnvVar, lang)
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"contextDelta": {"enabled": true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	served := false
	capture := func(_ context.Context, _ host.RuntimeLayout, _ *clitext.Messages, _ *clitext.Messages, _ []string, _ config.Config, _ language.Languages) error {
		served = true
		return nil
	}
	err := runServe(context.Background(), testRuntime(t), clitext.NewMessages(), clitext.NewMessages(), []string{"-config", path}, capture)
	if err == nil {
		t.Fatal("runServe accepted a config.json that is not JSON")
	}
	if served {
		t.Fatal("runServe served after refusing the configuration")
	}
	var stderr bytes.Buffer
	if code := reportErrorTo(clitext.NewMessages(), &stderr, err); code != 1 {
		t.Fatalf("reportErrorTo code = %d, want 1", code)
	}
	return stderr.String()
}

func TestRunServeServesBesideAContextDeltaReadAsOff(t *testing.T) {
	t.Setenv("HERRSCHER_STATE_DIR", t.TempDir())
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"contextDelta": {"enabled": "yes"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	var served config.Config
	capture := func(_ context.Context, _ host.RuntimeLayout, _ *clitext.Messages, _ *clitext.Messages, _ []string, cfg config.Config, _ language.Languages) error {
		served = cfg
		return nil
	}
	if err := runServe(context.Background(), testRuntime(t), clitext.NewMessages(), clitext.NewMessages(), []string{"-config", path}, capture); err != nil {
		t.Fatalf("runServe = %v, want it to serve", err)
	}
	if served.ContextDeltaEnabled() || len(served.Ignored) != 1 {
		t.Fatalf("served config = %+v, want the switch read as off and listed", served)
	}
}

func requireFragments(t *testing.T, lang, text string, fragments []string) {
	t.Helper()
	for _, fragment := range fragments {
		if !strings.Contains(text, fragment) {
			t.Fatalf("%s output = %q, want it to contain %q", lang, text, fragment)
		}
	}
	if strings.Contains(text, "contextdelta-enabled-value") {
		t.Fatalf("%s output = %q, shows the raw marker", lang, text)
	}
}
