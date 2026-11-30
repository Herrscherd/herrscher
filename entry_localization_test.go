package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/host"
	"github.com/Herrscherd/herrscher/core/language"
)

func TestRunRegistryVerbRefusesAContextDeltaThatIsNotABooleanInBothLanguages(t *testing.T) {
	cases := map[string][]string{
		"en": {"contextDelta.enabled", `"yes"`, "takes true or false"},
		"fr": {"contextDelta.enabled", `"yes"`, "accepte true ou false"},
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

func TestRunBridgeRefusesAContextDeltaThatIsNotABooleanInBothLanguages(t *testing.T) {
	cases := map[string][]string{
		"en": {"contextDelta.enabled", `"yes"`, "takes true or false"},
		"fr": {"contextDelta.enabled", `"yes"`, "accepte true ou false"},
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

func refusedEntryOutput(t *testing.T, lang string, enter func() error) string {
	t.Helper()
	stateDir := t.TempDir()
	t.Setenv("HERRSCHER_STATE_DIR", stateDir)
	t.Setenv(language.EnvVar, lang)
	if err := os.WriteFile(filepath.Join(stateDir, "config.json"), []byte(`{"contextDelta": {"enabled": "yes"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	err := enter()
	if err == nil {
		t.Fatal("the entry accepted a contextDelta.enabled that is not a boolean")
	}
	var stderr bytes.Buffer
	if code := reportErrorTo(clitext.NewMessages(), &stderr, err); code != 1 {
		t.Fatalf("reportErrorTo code = %d, want 1", code)
	}
	return stderr.String()
}
