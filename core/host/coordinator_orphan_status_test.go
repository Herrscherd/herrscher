package host

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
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

const (
	statusLeakPath   = "/srv/private/repo"
	statusLeakSecret = "token=sk-SECRET-123"
)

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
			status := delegateStatusWith(language.lang, &erroringCoord{err: errors.New("git " + statusLeakPath + " " + statusLeakSecret)})
			assertNoRawCause(t, status)
			if status != language.label {
				t.Fatalf("public status = %q, want the fixed label %q", status, language.label)
			}
		})
		t.Run(language.name+" orphan with a failing rollback", func(t *testing.T) {
			closer := &fakeCloser{err: errors.New("close " + statusLeakPath + " " + statusLeakSecret)}
			status := delegateStatusWith(language.lang, orphanCoordinator(closer, fakeAgents{known: map[string]bool{"scripter": true}},
				[]state.Session{{Name: "lead", Project: "proj", Worktree: "/wt/lead"}}))
			assertNoRawCause(t, status)
			if !strings.Contains(status, "lead-scripter") || !strings.HasSuffix(status, "herrscher session close lead-scripter") {
				t.Fatalf("public status %q does not carry the orphan notice", status)
			}
		})
	}
}

func TestEveryCoordinationStatusNamesTheOrphan(t *testing.T) {
	launches := []struct {
		name   string
		launch func(context.Context, *sessionDriver)
	}{
		{name: "handoff", launch: func(ctx context.Context, d *sessionDriver) { d.handoffTask(ctx, "scripter", "écris le module") }},
		{name: "route", launch: func(ctx context.Context, d *sessionDriver) { d.routeTask(ctx, "", "écris le module") }},
		{name: "fanout", launch: func(ctx context.Context, d *sessionDriver) {
			d.launchCohort(ctx, "scripter", []string{"écris le module"})
		}},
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
				status := statusAfter(language.lang, orphanCoordinator(closer, agents,
					[]state.Session{{Name: "lead", Project: "proj", Worktree: "/wt/lead"}}), launch.launch)

				assertNoRawCause(t, status)
				if !strings.Contains(status, language.want) || !strings.HasSuffix(status, "herrscher session close lead-scripter") {
					t.Fatalf("public status %q does not carry the whole orphan notice", status)
				}
			})
		}
	}
}

func delegateStatusWith(lang i18n.Language, coordinator contracts.Coordinator) string {
	return statusAfter(lang, coordinator, func(ctx context.Context, d *sessionDriver) {
		d.delegateTask(ctx, "scripter", "écris le module")
	})
}

func statusAfter(lang i18n.Language, coordinator contracts.Coordinator, launch func(context.Context, *sessionDriver)) string {
	d := newSessionDriver(newHostMessages(), clitext.NewMessages(), "lead", nil, nil, nil, io.Discard)
	d.operator = fixedLanguageSource(lang)
	d.coordinator = coordinator
	var emitted []contracts.Event
	d.emitTap = func(e contracts.Event) { emitted = append(emitted, e) }

	launch(cancelledContext(), d)

	return firstStatusText(emitted)
}

func assertNoRawCause(t *testing.T, status string) {
	t.Helper()
	if strings.Contains(status, statusLeakPath) || strings.Contains(status, statusLeakSecret) {
		t.Fatalf("public status %q carries the raw cause", status)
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
