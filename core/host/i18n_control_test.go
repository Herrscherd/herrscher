package host

import (
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestEveryCommandTheHostRendersHasItsTextInEveryLanguage(t *testing.T) {
	reg := operatorRegistryForTest(t)
	texts, err := clitext.LoadHostTexts()
	if err != nil {
		t.Fatal(err)
	}
	for _, lang := range i18n.Languages() {
		if _, err := reg.Specs(lang); err != nil {
			t.Fatalf("specs in %s: %v", lang, err)
		}
		if _, err := reg.Help(lang); err != nil {
			t.Fatalf("help in %s: %v", lang, err)
		}
	}
	for _, cmd := range reg.Commands() {
		if reg.Contributed(cmd.Path) {
			continue
		}
		assertKeyTextInEveryLanguage(t, texts, cmd.Help)
		for _, param := range cmd.Params {
			assertKeyTextInEveryLanguage(t, texts, param.Help)
		}
	}
}

func assertKeyTextInEveryLanguage(t *testing.T, texts clitext.HostTexts, raw string) {
	t.Helper()
	if raw == "" {
		return
	}
	key, err := clitext.DeclaredKey(raw)
	if err != nil {
		t.Fatal(err)
	}
	if missing := texts.Untexted(key); len(missing) > 0 {
		t.Errorf("key %q has no text in %v", raw, missing)
	}
}
