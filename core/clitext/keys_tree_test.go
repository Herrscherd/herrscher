package clitext

import (
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
)

func TestTheOverlapFaultRendersItsExactTextInEachLanguage(t *testing.T) {
	cases := []struct {
		name string
		lang i18n.Language
		want string
	}{
		{"English", i18n.English, "a mounted command overlaps a registered command"},
		{"French", i18n.French, "une commande montée chevauche une commande enregistrée"},
	}
	messages := NewMessages()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := messages.Text(c.lang, CliTreeFaultOverlap, nil)
			if err != nil {
				t.Fatalf("Text(%s): %v", c.name, err)
			}
			if got != c.want {
				t.Fatalf("Text(%s) = %q, want %q", c.name, got, c.want)
			}
		})
	}
}
