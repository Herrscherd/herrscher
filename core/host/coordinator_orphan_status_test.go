package host

import (
	"io"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestDelegateStatusCarriesTheWholeOrphanNotice(t *testing.T) {
	tests := []struct {
		name string
		lang i18n.Language
		want string
	}{
		{name: "english", lang: i18n.English, want: `session "lead-scripter" is still running`},
		{name: "french", lang: i18n.French, want: `la session "lead-scripter" reste en marche`},
	}
	for index := range tests {
		t.Run(tests[index].name, func(t *testing.T) {
			c := orphanCoordinator(&fakeCloser{err: errCloseRefused}, fakeAgents{known: map[string]bool{"scripter": true}},
				[]state.Session{{Name: "lead", Project: "proj", Worktree: "/wt/lead"}})
			d := newSessionDriver(newHostMessages(), clitext.NewMessages(), "lead", nil, nil, nil, io.Discard)
			d.operator = fixedLanguageSource(tests[index].lang)
			d.coordinator = c
			var emitted []contracts.Event
			d.emitTap = func(e contracts.Event) { emitted = append(emitted, e) }

			d.delegateTask(cancelledContext(), "scripter", "écris le module")

			status := firstStatusText(emitted)
			if !strings.Contains(status, tests[index].want) {
				t.Fatalf("status %q does not name the orphan %q", status, tests[index].want)
			}
			if !strings.HasSuffix(status, "herrscher session close lead-scripter") {
				t.Fatalf("status %q does not end with the close command, the notice was cut", status)
			}
		})
	}
}

func firstStatusText(events []contracts.Event) string {
	for index := range events {
		if events[index].T == eventwire.EventStatus {
			return events[index].Text
		}
	}
	return ""
}
