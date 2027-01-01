package plugincmd_test

import (
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
	"github.com/Herrscherd/herrscher/core/plugincmd"
)

func TestEveryPluginRefusalSpeaksTheLanguageOfTheOperator(t *testing.T) {
	translated := localized.NewSentinel(clitext.PluginEnvPrefixReserved, "reserved prefix")
	cases := map[string]struct {
		refusal error
		english string
		french  string
	}{
		"untranslated reason": {
			&plugincmd.RefusedError{Kind: "alpha", Reason: errors.New("commands cannot be read")},
			`plugin "alpha" refused: commands cannot be read`,
			"le plugin alpha est écarté, ses commandes ne sont pas montées : commands cannot be read",
		},
		"translated reason": {
			&plugincmd.RefusedError{Kind: "alpha", Reason: translated},
			`plugin "alpha" refused: reserved prefix`,
			"le plugin alpha est écarté, ses commandes ne sont pas montées : touche à une famille de variables que l'hôte et le système lisent",
		},
		"reserved kind": {
			&plugincmd.KindReservedError{Kind: "session"},
			`plugin kind "session" reuses a core command family`,
			"le genre de plugin session reprend une famille de commandes du cœur, il est refusé",
		},
		"claimed kind": {
			&plugincmd.KindClaimedError{Kind: "alpha"},
			`plugin kind "alpha" is the family of a connector`,
			"le genre de plugin alpha est la famille d'un connecteur : ses commandes sont écartées et le connecteur reste hébergé",
		},
		"closed memory family": {
			&plugincmd.MemoryFamilyError{Path: "acme keyed", Families: []string{"memory", "skill"}},
			`plugin memory verb "acme keyed" is outside the families memory, skill`,
			"le verbe mémoire du plugin « acme keyed » est écarté : le canal mémoire n'admet que les familles memory, skill",
		},
	}
	messages := clitext.NewMessages()
	for name, want := range cases {
		t.Run(name, func(t *testing.T) {
			if got := want.refusal.Error(); got != want.english {
				t.Errorf("Error() = %q, want %q", got, want.english)
			}
			if got, _ := messages.ErrorText(i18n.French, want.refusal); got != want.french {
				t.Errorf("French text = %q, want %q", got, want.french)
			}
		})
	}
}
