package host

import (
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/i18n/i18ntest"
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
	}
	leaves := reg.Index().Leaves()
	for index := range leaves {
		leaf := &leaves[index]
		if leaf.Contributed {
			continue
		}
		assertTextInEveryLanguage(t, texts, clitext.CommandHelpKey(leaf.Path))
		for _, param := range leaf.Params {
			assertKeyTextInEveryLanguage(t, texts, param.Help)
		}
	}
}

func TestEveryCatalogMessageIsDeclaredByAKeysFileOrAMountedLeaf(t *testing.T) {
	reg := operatorRegistryForTest(t)
	declared := clitext.DeclaredKeys()
	leaves := reg.Index().Leaves()
	for index := range leaves {
		leaf := &leaves[index]
		key := string(clitext.CommandHelpKey(leaf.Path))
		if _, declaredByAKeysFile := declared[key]; !declaredByAKeysFile {
			declared[key] = nil
		}
	}
	locales, err := clitext.Locales()
	if err != nil {
		t.Fatal(err)
	}
	i18ntest.CheckDeclared(t, declared, locales)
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
	assertTextInEveryLanguage(t, texts, key)
}

func assertTextInEveryLanguage(t *testing.T, texts clitext.HostTexts, key clitext.Key) {
	t.Helper()
	if missing := texts.Untexted(key); len(missing) > 0 {
		t.Errorf("key %q has no text in %v", key, missing)
	}
}
