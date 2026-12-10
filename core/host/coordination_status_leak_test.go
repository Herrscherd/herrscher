package host

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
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
	launch  func(context.Context, *sessionDriver)
	english string
	french  string
}

func refusalCases(cause error) []refusalCase {
	return []refusalCase{
		{
			name:    "handoff",
			coord:   &erroringCoord{err: cause},
			launch:  func(ctx context.Context, d *sessionDriver) { d.handoffTask(ctx, "scripter", "écris le module") },
			english: "handoff refused",
			french:  "passation refusée",
		},
		{
			name:    "route",
			coord:   &erroringCoord{err: cause},
			launch:  func(ctx context.Context, d *sessionDriver) { d.routeTask(ctx, "", "écris le module") },
			english: "route refused",
			french:  "routage refusé",
		},
		{
			name:    "seal",
			coord:   &erroringCoord{err: cause},
			launch:  func(ctx context.Context, d *sessionDriver) { d.sealCohort(ctx, 4) },
			english: "seal refused",
			french:  "scellement refusé",
		},
		{
			name:    "merge",
			coord:   &erroringCoord{err: cause},
			launch:  func(ctx context.Context, d *sessionDriver) { d.mergeWorker(ctx, "worker-1") },
			english: "merge refused",
			french:  "fusion refusée",
		},
		{
			name:  "partial fan-out keeps the launched count",
			coord: &partialFanOutCoord{erroringCoord: erroringCoord{err: cause}, spawned: []string{"scripter-1"}},
			launch: func(ctx context.Context, d *sessionDriver) {
				d.launchCohort(ctx, "scripter", []string{"écris le module"})
			},
			english: "partial fan-out: 1 launched",
			french:  "lancement incomplet : 1 lancés",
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
				status := statusAfter(language.lang, tc.coord, tc.launch)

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
				logged := warningsAfter(language.lang, tc.coord, tc.launch)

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
	logged := warningsAfter(i18n.English, coord, func(ctx context.Context, d *sessionDriver) {
		d.delegateTask(ctx, "scripter", "écris le module")
	})

	if !strings.Contains(logged, statusLeakPath) || !strings.Contains(logged, statusLeakSecret) {
		t.Fatalf("warnings log %q does not keep the orphan's rollback cause", logged)
	}
}

func TestPartialFanOutWithAnOrphanKeepsTheLaunchedCount(t *testing.T) {
	orphan := &orphanedSessionError{
		messages: newHostMessages(),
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
		{name: "english", lang: i18n.English, prefix: `partial fan-out: 1 launched, then session "lead-scripter" is still running`},
		{name: "french", lang: i18n.French, prefix: `lancement incomplet : 1 lancés, puis la session "lead-scripter" reste en marche`},
	}
	for _, language := range languages {
		t.Run(language.name, func(t *testing.T) {
			status := statusAfter(language.lang, coord, func(ctx context.Context, d *sessionDriver) {
				d.launchCohort(ctx, "scripter", []string{"écris le module"})
			})

			assertNoRawCause(t, status)
			if !strings.HasPrefix(status, language.prefix) || !strings.HasSuffix(status, "herrscher session close lead-scripter") {
				t.Fatalf("public status %q does not carry the launched count and the whole orphan notice", status)
			}
		})
	}
}

func warningsAfter(lang i18n.Language, coordinator contracts.Coordinator, launch func(context.Context, *sessionDriver)) string {
	var warnings bytes.Buffer
	d := newSessionDriver(newHostMessages(), clitext.NewMessages(), "lead", nil, nil, nil, &warnings)
	d.operator = fixedLanguageSource(lang)
	d.coordinator = coordinator
	launch(cancelledContext(), d)
	return warnings.String()
}
