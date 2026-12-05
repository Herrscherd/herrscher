package host

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
)

func TestAConfigSetRefusedForALiteralKeyNamesThePathAndTheCommand(t *testing.T) {
	cases := map[string]i18n.Language{"en": i18n.English, "fr": i18n.French}
	for name, lang := range cases {
		t.Run(name, func(t *testing.T) {
			path, body := writeLiteralKeyConfig(t)
			err := setThroughEditConfig(lang, path)
			requireLiteralKeyRefusal(t, err, path)
			if raw, readErr := os.ReadFile(path); readErr != nil || string(raw) != body {
				t.Fatalf("config.json = %q, %v, want it unchanged", raw, readErr)
			}
			if _, statErr := os.Stat(path + ".bak"); statErr == nil {
				t.Fatal("a backup was written beside the refused file")
			}
		})
	}
}

func writeLiteralKeyConfig(t *testing.T) (string, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.json")
	body := `{"keys": {"providers": {"anthropic": {"sources": [{"name": "main", "key": "KNOWN-LITERAL-VALUE"}]}}}, "compactAt": 80}`
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path, body
}

func setThroughEditConfig(lang i18n.Language, path string) error {
	language := func() i18n.Language { return lang }
	set := func(doc *config.Document, key string) error { return doc.Set(key, "70") }
	_, err := editConfig(clitext.NewMessages(), language, path, "compactAt", clitext.HostConfigSet, newEditLock(), set)
	return err
}

func requireLiteralKeyRefusal(t *testing.T, err error, path string) {
	t.Helper()
	for _, want := range []string{path, "herrscher vault set main", "anthropic"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("refusal %q does not contain %q", err, want)
		}
	}
	if !errors.Is(err, config.ErrKeysLiteral) {
		t.Fatalf("refusal does not wrap the sentinel: %v", err)
	}
}
