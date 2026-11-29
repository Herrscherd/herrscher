package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/host"
	"github.com/Herrscherd/herrscher/core/language"
)

func TestRunServeRefusesAContextDeltaThatIsNotABooleanInBothLanguages(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"contextDelta": {"enabled": "yes"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	served := false
	capture := func(_ context.Context, _ host.RuntimeLayout, _ *clitext.Messages, _ *host.Messages, _ []string, _ config.Config, _ language.Languages) error {
		served = true
		return nil
	}
	messages := host.NewMessages()
	err := runServe(context.Background(), testRuntime(t), testMessages(), messages, []string{"-config", path}, capture)
	if err == nil {
		t.Fatal("runServe accepted a contextDelta.enabled that is not a boolean")
	}
	if served {
		t.Fatal("runServe served after refusing the configuration")
	}
	for name, lang := range map[string]i18n.Language{"English": i18n.English, "French": i18n.French} {
		text := messages.Localize(clitext.NewMessages(), lang, err).Error()
		if !strings.Contains(text, "contextDelta.enabled") || !strings.Contains(text, `"yes"`) {
			t.Fatalf("%s error = %q, want the key and the value received named", name, text)
		}
		if strings.Contains(text, "contextdelta-enabled-value") {
			t.Fatalf("%s error = %q, shows the raw marker", name, text)
		}
	}
}
