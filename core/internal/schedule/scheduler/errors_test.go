package scheduler

import (
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestTheRefusalsToFireNameTheScheduleInTheLanguageOfTheCaller(t *testing.T) {
	cases := []struct {
		name    string
		refusal clitext.PhraseError
		english string
		french  string
	}{
		{"busy", &BusyError{Name: "digest"}, `schedule "digest" already has a turn in flight`, `la planification "digest" a déjà un tour en cours`},
		{"not taken", &NotTakenError{Name: "digest"}, `schedule "digest": no session took the task, see the daemon log`, `planification "digest" : aucune session n'a pris la tâche, voir le journal du démon`},
		{"no daemon", &NoDaemonError{Name: "digest"}, "no running daemon to fire \"digest\": `schedule run` needs `herrscher serve`", "aucun démon en marche pour déclencher \"digest\" : `schedule run` a besoin de `herrscher serve`"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.refusal.Error(); got != tc.english {
				t.Errorf("Error() = %q, want %q", got, tc.english)
			}
			if got := tc.refusal.Phrase(clitext.NewMessages(), i18n.French); got != tc.french {
				t.Errorf("Phrase(fr) = %q, want %q", got, tc.french)
			}
		})
	}
}
