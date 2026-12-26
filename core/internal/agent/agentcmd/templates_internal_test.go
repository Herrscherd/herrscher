package agentcmd

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
)

func templatesIn(lang i18n.Language) []soulTemplate {
	cmds := commands{Needs: Needs{Messages: clitext.NewMessages(), Language: func() i18n.Language { return lang }}}
	return cmds.soulTemplateList()
}

func TestTheArtistTemplateCarriesItsTag(t *testing.T) {
	got := templatesIn(i18n.English)
	if tags := got[2].Tags; len(tags) != 1 || tags[0] != "art" {
		t.Fatalf("artist tags = %v, want [art]", tags)
	}
}

func TestEveryTemplateHasItsTextInBothLanguages(t *testing.T) {
	for _, lang := range []i18n.Language{i18n.English, i18n.French} {
		got := templatesIn(lang)
		for index := range got {
			template := &got[index]
			if template.Name == "" || strings.HasPrefix(template.Name, "cli.") {
				t.Fatalf("%s template %d has no name: %q", lang, index, template.Name)
			}
			if template.Description == "" || strings.HasPrefix(template.Description, "cli.") {
				t.Fatalf("%s template %q has no description: %q", lang, template.Name, template.Description)
			}
			if template.Soul == "" && index != 0 {
				t.Fatalf("%s template %q has no soul", lang, template.Name)
			}
		}
	}
}

func TestEveryTemplateSoulFitsTheSoulLimit(t *testing.T) {
	for _, lang := range []i18n.Language{i18n.English, i18n.French} {
		for _, template := range templatesIn(lang) {
			if runes := utf8.RuneCountInString(template.Soul); runes > agent.MaxSoulRunes {
				t.Fatalf("%s soul of %q is %d runes, over %d", lang, template.Name, runes, agent.MaxSoulRunes)
			}
		}
	}
}
