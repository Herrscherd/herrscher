package clitext

import (
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
)

func TestTheUntextedKeyFaultRendersItsExactTextInEachLanguage(t *testing.T) {
	cases := []struct {
		name string
		lang i18n.Language
		want string
	}{
		{"English", i18n.English, "a help key of a mounted command has no text in every language"},
		{"French", i18n.French, "une clé d'aide d'une commande montée n'a pas de texte dans chaque langue"},
	}
	messages := NewMessages()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := messages.Text(c.lang, CliTreeFaultKeyText, nil)
			if err != nil {
				t.Fatalf("Text(%s): %v", c.name, err)
			}
			if got != c.want {
				t.Fatalf("Text(%s) = %q, want %q", c.name, got, c.want)
			}
		})
	}
}
