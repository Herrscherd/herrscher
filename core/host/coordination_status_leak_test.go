package host

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type partialFanOutCoord struct {
	erroringCoord

	spawned []string
}

func (c *partialFanOutCoord) FanOut(context.Context, contracts.FanOutRequest) ([]string, error) {
	return c.spawned, c.err
}

type refusalCase struct {
	name    string
	coord   contracts.Coordinator
	verb    string
	input   contracts.Input
	english string
	french  string
}

func refusalCases(cause error) []refusalCase {
	return []refusalCase{
		{
			name:    "relay",
			coord:   &erroringCoord{err: cause},
			verb:    verbRelay,
			input:   contracts.Input{Args: map[string]string{paramAgent: "scripter", paramTask: "écris le module"}},
			english: "handoff refused",
			french:  "passation refusée",
		},
		{
			name:    "done",
			coord:   &erroringCoord{err: cause},
			verb:    verbDone,
			input:   contracts.Input{Args: map[string]string{paramSummary: "fini"}},
			english: "report refused",
			french:  "rapport refusé",
		},
		{
			name:    "route",
			coord:   &erroringCoord{err: cause},
			verb:    verbRoute,
			input:   contracts.Input{Args: map[string]string{paramTask: "écris le module"}},
			english: "route refused",
			french:  "routage refusé",
		},
		{
			name:    "seal",
			coord:   &erroringCoord{err: cause},
			verb:    verbSeal,
			input:   contracts.Input{Args: map[string]string{paramExpect: "4"}},
			english: "seal refused",
			french:  "scellement refusé",
		},
		{
			name:    "merge",
			coord:   &erroringCoord{err: cause},
			verb:    verbMerge,
			input:   contracts.Input{Args: map[string]string{paramWorker: "worker-1"}},
			english: "merge refused",
			french:  "fusion refusée",
		},
		{
			name:    "partial fan-out keeps the launched count",
			coord:   &partialFanOutCoord{erroringCoord: erroringCoord{err: cause}, spawned: []string{"scripter-1"}},
			verb:    verbFanout,
			input:   contracts.Input{Args: map[string]string{paramAgent: "scripter"}, Rest: []string{"écris le module"}},
			english: "partial fan-out: 1 launched",
			french:  "lancement incomplet : 1 lancé",
		},
	}
}

func TestCoordinationStatusesNeverCarryTheRawCause(t *testing.T) {
	cause := errors.New("git " + statusLeakPath + " " + statusLeakSecret)
	languages := []struct {
		name  string
		lang  i18n.Language
		label func(refusalCase) string
	}{
		{name: "english", lang: i18n.English, label: func(c refusalCase) string { return c.english }},
		{name: "french", lang: i18n.French, label: func(c refusalCase) string { return c.french }},
	}
	for _, tc := range refusalCases(cause) {
		for _, language := range languages {
			t.Run(tc.name+" "+language.name, func(t *testing.T) {
				status, _ := verbOutcome(t, language.lang, tc.coord, tc.verb, tc.input)

				assertNoRawCause(t, status)
				if want := language.label(tc); status != want {
					t.Fatalf("public status = %q, want the stable label %q", status, want)
				}
			})
		}
	}
}

func TestCoordinationRefusalCauseReachesTheWarningsLog(t *testing.T) {
	cause := errors.New("git " + statusLeakPath + " " + statusLeakSecret)
	languages := []struct {
		name  string
		lang  i18n.Language
		label func(refusalCase) string
	}{
		{name: "english", lang: i18n.English, label: func(c refusalCase) string { return c.english }},
		{name: "french", lang: i18n.French, label: func(c refusalCase) string { return c.french }},
	}
	for _, tc := range refusalCases(cause) {
		for _, language := range languages {
			t.Run(tc.name+" "+language.name, func(t *testing.T) {
				_, logged := verbOutcome(t, language.lang, tc.coord, tc.verb, tc.input)

				if !strings.Contains(logged, language.label(tc)) {
					t.Fatalf("warnings log %q does not name the refusal %q", logged, language.label(tc))
				}
				if !strings.Contains(logged, statusLeakPath) || !strings.Contains(logged, statusLeakSecret) {
					t.Fatalf("warnings log %q does not keep the technical cause for the operator", logged)
				}
			})
		}
	}
}

func TestDelegationRefusalCauseReachesTheWarningsLog(t *testing.T) {
	closer := &fakeCloser{err: errors.New("close " + statusLeakPath + " " + statusLeakSecret)}
	coord := orphanCoordinator(closer, fakeAgents{known: map[string]bool{"scripter": true}},
		[]state.Session{{Name: "lead", Project: "proj", Worktree: "/wt/lead"}})
	_, logged := verbOutcome(t, i18n.English, coord, verbDelegate, delegateInput())

	if !strings.Contains(logged, statusLeakPath) || !strings.Contains(logged, statusLeakSecret) {
		t.Fatalf("warnings log %q does not keep the orphan's rollback cause", logged)
	}
}

func TestPartialFanOutWithAnOrphanKeepsTheLaunchedCount(t *testing.T) {
	orphan := &orphanedSessionError{
		messages: clitext.NewMessages(),
		Session:  "lead-scripter",
		seed:     errors.New("seed " + statusLeakPath),
		rollback: errors.New("close " + statusLeakPath + " " + statusLeakSecret),
	}
	coord := &partialFanOutCoord{erroringCoord: erroringCoord{err: orphan}, spawned: []string{"scripter-1"}}
	languages := []struct {
		name   string
		lang   i18n.Language
		prefix string
	}{
		{name: "english", lang: i18n.English, prefix: `partial fan-out: 1 launched, then session "lead-scripter"`},
		{name: "french", lang: i18n.French, prefix: `lancement incomplet : 1 lancé, puis la session "lead-scripter"`},
	}
	for _, language := range languages {
		t.Run(language.name, func(t *testing.T) {
			status, _ := verbOutcome(t, language.lang, coord, verbFanout, fanOutInput())

			assertNoRawCause(t, status)
			if !strings.HasPrefix(status, language.prefix) || !strings.HasSuffix(status, "herrscher session close lead-scripter") {
				t.Fatalf("public status %q does not carry the launched count and the whole orphan notice", status)
			}
		})
	}
}

func TestOrphanReportStatusKeepsTheCloseCommand(t *testing.T) {
	languages := []struct {
		name string
		lang i18n.Language
		want string
	}{
		{name: "english", lang: i18n.English, want: `session "lead-scripter" is an orphan`},
		{name: "french", lang: i18n.French, want: `la session "lead-scripter" est orpheline`},
	}
	for _, language := range languages {
		t.Run(language.name, func(t *testing.T) {
			cause := &orphanReportError{messages: clitext.NewMessages(), Session: "lead-scripter"}
			h := newCoordinationHarness(t, &erroringCoord{err: cause}, nil, fixedLanguageSource(language.lang))
			if _, err := h.reg.Run(h.ctx(t), []string{nsSession, verbDone}, contracts.Input{Args: map[string]string{paramSummary: "fini"}}); err == nil {
				t.Fatal("done succeeded, want a refusal")
			}
			status := firstStatusText(h.events.all())

			if !strings.HasPrefix(status, language.want) || !strings.HasSuffix(status, "herrscher session close lead-scripter") {
				t.Fatalf("public status %q does not name the orphan and its close command", status)
			}
			events := h.events.all()
			if len(events) < 2 || events[1].Coordination == nil || events[1].Coordination.Summary != status {
				t.Fatalf("report_failed summary does not match the public status %q", status)
			}
		})
	}
}

func TestCohortStatusesAgreeInNumber(t *testing.T) {
	tests := []struct {
		name   string
		lang   i18n.Language
		key    clitext.Key
		params map[string]any
		want   string
	}{
		{name: "one partial, french", lang: i18n.French, key: clitext.CoordinationFanoutPartial, params: map[string]any{clitext.ParamCount: 1}, want: "lancement incomplet : 1 lancé"},
		{name: "two partial, french", lang: i18n.French, key: clitext.CoordinationFanoutPartial, params: map[string]any{clitext.ParamCount: 2}, want: "lancement incomplet : 2 lancés"},
		{name: "one worker, english", lang: i18n.English, key: clitext.CoordinationLaunched, params: map[string]any{clitext.ParamCount: 1, "Workers": "w"}, want: "cohort launched: 1 worker (w)"},
		{name: "two workers, french", lang: i18n.French, key: clitext.CoordinationLaunched, params: map[string]any{clitext.ParamCount: 2, "Workers": "v, w"}, want: "cohorte lancée : 2 workers (v, w)"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := clitext.NewMessages().For(tc.lang).Text(tc.key, tc.params); got != tc.want {
				t.Fatalf("text = %q, want %q", got, tc.want)
			}
		})
	}
}

func verbOutcome(t *testing.T, lang i18n.Language, coord contracts.Coordinator, verb string, input contracts.Input) (string, string) {
	t.Helper()
	h := newCoordinationHarness(t, coord, nil, fixedLanguageSource(lang))
	if _, err := h.reg.Run(h.ctx(t), []string{nsSession, verb}, input); err == nil {
		t.Fatalf("%s succeeded, want a refusal", verb)
	}
	return firstStatusText(h.events.all()), h.warnings.String()
}

func delegateInput() contracts.Input {
	return contracts.Input{Args: map[string]string{paramAgent: "scripter", paramTask: "écris le module"}}
}

func fanOutInput() contracts.Input {
	return contracts.Input{Args: map[string]string{paramAgent: "scripter"}, Rest: []string{"écris le module"}}
}

func assertNoRawCause(t *testing.T, status string) {
	t.Helper()
	if strings.Contains(status, statusLeakPath) || strings.Contains(status, statusLeakSecret) {
		t.Fatalf("public status %q carries the raw cause", status)
	}
}

const (
	statusLeakPath   = "/srv/private/repo"
	statusLeakSecret = "token=sk-SECRET-123"
)

func firstStatusText(events []contracts.Event) string {
	for index := range events {
		if events[index].T == eventwire.EventStatus && events[index].Text != "" {
			return events[index].Text
		}
	}
	return ""
}
