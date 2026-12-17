package host

import (
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
)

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
