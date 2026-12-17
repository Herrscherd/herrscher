package host

import (
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/i18n/i18ntest"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestEveryDeclaredKeyHasItsTextInEveryLanguage(t *testing.T) {
	locales, err := clitext.Locales()
	if err != nil {
		t.Fatal(err)
	}
	declared := make(map[string][]string)
	for key, fields := range clitext.Declared() {
		declared[string(key)] = fields
	}
	i18ntest.CheckDeclared(t, declared, locales)
}

func TestEveryCommandTheHostRendersHasItsTextInEveryLanguage(t *testing.T) {
	reg := operatorRegistryForTest(t)
	for _, lang := range i18n.Languages() {
		if _, err := reg.Specs(lang); err != nil {
			t.Fatalf("specs in %s: %v", lang, err)
		}
		if _, err := reg.Help(lang); err != nil {
			t.Fatalf("help in %s: %v", lang, err)
		}
	}
}

func TestEveryMountedLeafKeyIsDeclared(t *testing.T) {
	reg := operatorRegistryForTest(t)
	for _, spec := range reg.Index().Specs() {
		if _, err := clitext.DeclaredKey(spec.Help); err != nil {
			t.Fatalf("command %v: %v", spec.Path, err)
		}
		for _, param := range spec.Params {
			if _, err := clitext.DeclaredKey(param.Help); err != nil {
				t.Fatalf("command %v, param %s: %v", spec.Path, param.Name, err)
			}
		}
	}
}
