package host

import (
	"errors"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/internal/agent"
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

			status, _ := verbOutcome(t, tests[index].lang, c, verbDelegate, delegateInput())

			if !strings.Contains(status, tests[index].want) {
				t.Fatalf("status %q does not name the orphan %q", status, tests[index].want)
			}
			if !strings.HasSuffix(status, "herrscher session close lead-scripter") {
				t.Fatalf("status %q does not end with the close command, the notice was cut", status)
			}
		})
	}
}

func TestRefusalStatusNeverCarriesRawCauses(t *testing.T) {
	languages := []struct {
		name  string
		lang  i18n.Language
		label string
	}{
		{name: "english", lang: i18n.English, label: "delegate refused"},
		{name: "french", lang: i18n.French, label: "delegate refusé"},
	}
	for _, language := range languages {
		t.Run(language.name+" ordinary delegation error", func(t *testing.T) {
			status, _ := verbOutcome(t, language.lang, &erroringCoord{err: errors.New("git " + statusLeakPath + " " + statusLeakSecret)}, verbDelegate, delegateInput())
			assertNoRawCause(t, status)
			if status != language.label {
				t.Fatalf("public status = %q, want the fixed label %q", status, language.label)
			}
		})
		t.Run(language.name+" orphan with a failing rollback", func(t *testing.T) {
			closer := &fakeCloser{err: errors.New("close " + statusLeakPath + " " + statusLeakSecret)}
			status, _ := verbOutcome(t, language.lang, orphanCoordinator(closer, fakeAgents{known: map[string]bool{"scripter": true}},
				[]state.Session{{Name: "lead", Project: "proj", Worktree: "/wt/lead"}}), verbDelegate, delegateInput())
			assertNoRawCause(t, status)
			if !strings.Contains(status, "lead-scripter") || !strings.HasSuffix(status, "herrscher session close lead-scripter") {
				t.Fatalf("public status %q does not carry the orphan notice", status)
			}
		})
	}
}

func TestEveryCoordinationStatusNamesTheOrphan(t *testing.T) {
	launches := []struct {
		name  string
		verb  string
		input contracts.Input
	}{
		{name: "relay", verb: verbRelay, input: delegateInput()},
		{name: "route", verb: verbRoute, input: contracts.Input{Args: map[string]string{paramTask: "écris le module"}}},
		{name: "fanout", verb: verbFanout, input: fanOutInput()},
	}
	languages := []struct {
		name string
		lang i18n.Language
		want string
	}{
		{name: "english", lang: i18n.English, want: `session "lead-scripter" is still running`},
		{name: "french", lang: i18n.French, want: `la session "lead-scripter" reste en marche`},
	}
	for _, launch := range launches {
		for _, language := range languages {
			t.Run(launch.name+" "+language.name, func(t *testing.T) {
				closer := &fakeCloser{err: errors.New("close " + statusLeakPath + " " + statusLeakSecret)}
				agents := fakeAgents{
					known:  map[string]bool{"scripter": true},
					roster: []agent.Agent{{Name: "scripter", Tags: []string{"module"}}},
				}
				status, _ := verbOutcome(t, language.lang, orphanCoordinator(closer, agents,
					[]state.Session{{Name: "lead", Project: "proj", Worktree: "/wt/lead"}}), launch.verb, launch.input)

				assertNoRawCause(t, status)
				if !strings.Contains(status, language.want) || !strings.HasSuffix(status, "herrscher session close lead-scripter") {
					t.Fatalf("public status %q does not carry the whole orphan notice", status)
				}
			})
		}
	}
}
