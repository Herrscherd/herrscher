package coordinationcmd

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/coordination"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"
)

const (
	leakedPath   = "/srv/private/repo"
	leakedSecret = "token=sk-SECRET-123"
)

var errRaw = errors.New("git " + leakedPath + " " + leakedSecret)

func TestEveryVerbSpeaksForTheSessionThatCalls(t *testing.T) {
	for _, tc := range []struct {
		asked verbCall
		want  any
		reply string
	}{
		{
			ask(verbDelegate, map[string]string{paramAgent: "scripter", paramTask: "read", paramRole: "research"}),
			gateway.DelegateRequest{FromSession: "lead", ToAgent: "scripter", Task: "read", Role: "research"},
			"routed to scripter: lead-scripter",
		},
		{
			ask(verbFanout, map[string]string{paramAgent: "scripter", paramRole: "research"}, "module A", "module B"),
			gateway.FanOutRequest{FromSession: "lead", ToAgent: "scripter", Tasks: []string{"module A", "module B"}, Role: "research"},
			"cohort launched: 2 workers (w1, w2)",
		},
		{
			ask(verbRoute, map[string]string{paramTask: "read", paramRole: "research"}),
			gateway.RouteRequest{FromSession: "lead", Task: "read", Role: "research"},
			"routed to netter: lead-netter",
		},
		{sealing(), gateway.SealRequest{FromSession: "lead", Expected: 3}, "cohort sealed at 3"},
		{merging(), gateway.MergeRequest{FromSession: "lead", Worker: "w"}, "merge handled for lead"},
		{reporting(), gateway.ReportRequest{FromSession: "lead", Summary: "done"}, "report delivered to lead"},
		{relaying(), gateway.HandoffRequest{FromSession: "lead", ToAgent: "scripter", Task: "read"}, "routed to scripter: lead-scripter"},
	} {
		t.Run(tc.asked.verb, func(t *testing.T) {
			coordinator := &askedCoordinator{launched: []string{"w1", "w2"}}
			reply, err := deskOf(t, i18n.English, coordinator).run(fromLead(t), tc.asked)
			if err != nil {
				t.Fatal(err)
			}
			if want := []string{spelled(tc.want)}; !slices.Equal(coordinator.asked, want) {
				t.Fatalf("asked %v, want %v", coordinator.asked, want)
			}
			if reply != tc.reply {
				t.Fatalf("reply = %q, want %q", reply, tc.reply)
			}
		})
	}
}

func TestADelegationCarriesTheApprovalModeAsked(t *testing.T) {
	coordinator := &askedCoordinator{}
	asked := ask(verbDelegate, map[string]string{paramAgent: "scripter", paramTask: "read", paramApprovals: " plan "})
	if _, err := deskOf(t, i18n.English, coordinator).run(fromLead(t), asked); err != nil {
		t.Fatal(err)
	}
	if coordinator.approvals != "plan" {
		t.Fatalf("approvals = %q, want plan", coordinator.approvals)
	}
}

func TestADelegationUnderAnUnknownApprovalModeAsksNothing(t *testing.T) {
	errUnknownMode := errors.New("unknown mode")
	coordinator := &askedCoordinator{}
	d := newDesk(t, i18n.English, func(needs *Needs) {
		needs.Coordinator = func() (Coordinator, error) { return coordinator, nil }
		needs.CheckApprovals = func(string) error { return errUnknownMode }
	})
	asked := ask(verbDelegate, map[string]string{paramAgent: "scripter", paramTask: "read", paramApprovals: "whatever"})
	if _, err := d.run(fromLead(t), asked); !errors.Is(err, errUnknownMode) {
		t.Fatalf("err = %v, want the refusal of the mode", err)
	}
	if len(coordinator.asked) != 0 {
		t.Fatalf("asked %v, want nothing", coordinator.asked)
	}
}

func TestTheReplyIsInTheLanguageOfTheCaller(t *testing.T) {
	reply, err := deskOf(t, i18n.French, &askedCoordinator{}).run(fromLead(t), delegation())
	if err != nil {
		t.Fatal(err)
	}
	if reply != "routé vers scripter : lead-scripter" {
		t.Fatalf("reply = %q, want the French one", reply)
	}
}

func TestTheSessionThatCallsSeesHowEachVerbEnded(t *testing.T) {
	errRefused := errors.New("refused")
	orphan := &coordination.OrphanedSessionError{Session: "w"}
	const orphanNotice = `session "w" is still running: its seeding timed out and its rollback failed. Close it by hand with herrscher session close w`
	for _, tc := range []struct {
		name        string
		coordinator *askedCoordinator
		asked       verbCall
		want        []contracts.Event
	}{
		{"delegated", &askedCoordinator{}, delegation(), []contracts.Event{
			outcome(contracts.CoordinationEvent{Kind: "delegated", SourceSession: "lead", TargetSession: "lead-scripter", Agent: "scripter"}),
		}},
		{"delegation refused", &askedCoordinator{refusal: errRefused}, delegation(), []contracts.Event{
			status("delegate refused"),
			outcome(contracts.CoordinationEvent{Kind: "delegate_failed", SourceSession: "lead", Agent: "scripter", Summary: "delegate refused"}),
		}},
		{"fanned out", &askedCoordinator{launched: []string{"w1", "w2"}}, fanOut(), []contracts.Event{status("cohort launched: 2 workers (w1, w2)")}},
		{"fanned out in part", &askedCoordinator{launched: []string{"w1"}, refusal: errRefused}, fanOut(), []contracts.Event{status("partial fan-out: 1 launched")}},
		{
			"fanned out in part with an orphan",
			&askedCoordinator{launched: []string{"w1"}, refusal: orphan},
			fanOut(),
			[]contracts.Event{status("partial fan-out: 1 launched, then " + orphanNotice)},
		},
		{"routed", &askedCoordinator{}, routing(), []contracts.Event{status("routed to netter: lead-netter")}},
		{"route refused", &askedCoordinator{refusal: errRefused}, routing(), []contracts.Event{status("route refused")}},
		{"sealed", &askedCoordinator{}, sealing(), []contracts.Event{status("cohort sealed at 3")}},
		{"seal refused with an orphan", &askedCoordinator{refusal: orphan}, sealing(), []contracts.Event{status(orphanNotice)}},
		{"merged", &askedCoordinator{}, merging(), []contracts.Event{status("merge handled for lead")}},
		{"merge refused", &askedCoordinator{refusal: errRefused}, merging(), []contracts.Event{status("merge refused")}},
		{"reported", &askedCoordinator{}, reporting(), []contracts.Event{
			status("report delivered to lead"),
			outcome(contracts.CoordinationEvent{Kind: "reported", SourceSession: "lead", ParentSession: "lead", Summary: "done"}),
		}},
		{"report refused", &askedCoordinator{refusal: errRefused}, reporting(), []contracts.Event{
			status("report refused"),
			outcome(contracts.CoordinationEvent{Kind: "report_failed", SourceSession: "lead", Summary: "report refused"}),
		}},
		{"relayed", &askedCoordinator{}, relaying(), nil},
		{"relay refused", &askedCoordinator{refusal: errRefused}, relaying(), []contracts.Event{status("handoff refused")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := deskOf(t, i18n.English, tc.coordinator)
			if _, err := d.run(fromLead(t), tc.asked); !errors.Is(err, tc.coordinator.refusal) {
				t.Fatalf("err = %v, want %v", err, tc.coordinator.refusal)
			}
			if got, want := eventsJSON(t, d.published), eventsJSON(t, tc.want); got != want {
				t.Fatalf("events = %s, want %s", got, want)
			}
		})
	}
}

func requireLabelled(t *testing.T, lang i18n.Language, asked verbCall, label string) {
	t.Helper()
	d := deskOf(t, lang, &askedCoordinator{launched: []string{"w1"}, refusal: errRaw})
	if _, err := d.run(fromLead(t), asked); !errors.Is(err, errRaw) {
		t.Fatalf("err = %v, want the cause kept", err)
	}
	if got := d.firstStatus(); got != label {
		t.Fatalf("status = %q, want only the label %q", got, label)
	}
	if want := (warned{"lead", label, errRaw}); len(d.warnings) != 1 || d.warnings[0] != want {
		t.Fatalf("warnings = %+v, want one %+v", d.warnings, want)
	}
}

func requireCloseCommand(t *testing.T, status, want string) {
	t.Helper()
	if !strings.Contains(status, want) || !strings.HasSuffix(status, "herrscher session close lead-scripter") {
		t.Fatalf("status = %q, want %q then the close command", status, want)
	}
	if strings.Contains(status, leakedPath) || strings.Contains(status, leakedSecret) {
		t.Fatalf("status %q carries the raw cause", status)
	}
}

func TestARefusalShowsALabelAndLogsItsCause(t *testing.T) {
	for _, tc := range []struct {
		asked   verbCall
		english string
		french  string
	}{
		{delegation(), "delegate refused", "delegate refusé"},
		{fanOut(), "partial fan-out: 1 launched", "lancement incomplet : 1 lancé"},
		{routing(), "route refused", "routage refusé"},
		{sealing(), "seal refused", "scellement refusé"},
		{merging(), "merge refused", "fusion refusée"},
		{reporting(), "report refused", "rapport refusé"},
		{relaying(), "handoff refused", "passation refusée"},
	} {
		for lang, label := range map[i18n.Language]string{i18n.English: tc.english, i18n.French: tc.french} {
			t.Run(tc.asked.verb+" "+lang.String(), func(t *testing.T) {
				requireLabelled(t, lang, tc.asked, label)
			})
		}
	}
}

func TestAPartialFanOutKeepsTheLaunchedCountNextToTheSessionLeftBehind(t *testing.T) {
	left := errors.Join(&coordination.OrphanedSessionError{Session: "lead-scripter"}, errRaw)
	for lang, want := range map[i18n.Language]string{
		i18n.English: `partial fan-out: 1 launched, then session "lead-scripter"`,
		i18n.French:  `lancement incomplet : 1 lancé, puis la session "lead-scripter"`,
	} {
		t.Run(lang.String(), func(t *testing.T) {
			d := deskOf(t, lang, &askedCoordinator{launched: []string{"w1"}, refusal: left})
			if _, err := d.run(fromLead(t), fanOut()); !errors.Is(err, errRaw) {
				t.Fatalf("err = %v, want the cause kept", err)
			}
			status := d.firstStatus()
			if !strings.HasPrefix(status, want) {
				t.Fatalf("status = %q, want it to start with %q", status, want)
			}
			requireCloseCommand(t, status, want)
		})
	}
}

func TestEveryVerbNamesTheSessionLeftBehindWithoutItsCause(t *testing.T) {
	left := errors.Join(&coordination.OrphanedSessionError{Session: "lead-scripter"}, errRaw)
	for _, asked := range everyVerb() {
		for lang, want := range map[i18n.Language]string{
			i18n.English: `session "lead-scripter" is still running`,
			i18n.French:  `la session "lead-scripter" reste en marche`,
		} {
			t.Run(asked.verb+" "+lang.String(), func(t *testing.T) {
				d := deskOf(t, lang, &askedCoordinator{refusal: left})
				if _, err := d.run(fromLead(t), asked); err == nil {
					t.Fatal("the verb succeeded, want a refusal")
				}
				requireCloseCommand(t, d.firstStatus(), want)
			})
		}
	}
}

func TestAReportFromAnOrphanSaysHowToCloseIt(t *testing.T) {
	for lang, want := range map[i18n.Language]string{
		i18n.English: `session "lead-scripter" is an orphan`,
		i18n.French:  `la session "lead-scripter" est orpheline`,
	} {
		t.Run(lang.String(), func(t *testing.T) {
			d := deskOf(t, lang, &askedCoordinator{refusal: &coordination.OrphanReportError{Session: "lead-scripter"}})
			if _, err := d.run(fromLead(t), reporting()); err == nil {
				t.Fatal("the report succeeded, want a refusal")
			}
			got := d.firstStatus()
			if !strings.HasPrefix(got, want) || !strings.HasSuffix(got, "herrscher session close lead-scripter") {
				t.Fatalf("status %q does not name the orphan and its close command", got)
			}
			status := eventview.BodyAs[contracts.StatusCoordinationEvent](d.published[1].Body)
			if len(d.published) != 2 || status.Coordination.Summary != got {
				t.Fatalf("the summary of the refused report does not match the status %q", got)
			}
		})
	}
}

func TestStatusesOfACohortAgreeInNumber(t *testing.T) {
	for _, tc := range []struct {
		name     string
		lang     i18n.Language
		launched []string
		refusal  error
		want     string
	}{
		{"one launched in part", i18n.French, []string{"w"}, errRaw, "lancement incomplet : 1 lancé"},
		{"two launched in part", i18n.French, []string{"v", "w"}, errRaw, "lancement incomplet : 2 lancés"},
		{"one launched", i18n.English, []string{"w"}, nil, "cohort launched: 1 worker (w)"},
		{"two launched", i18n.French, []string{"v", "w"}, nil, "cohorte lancée : 2 workers (v, w)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := deskOf(t, tc.lang, &askedCoordinator{launched: tc.launched, refusal: tc.refusal})
			if _, err := d.run(fromLead(t), fanOut()); !errors.Is(err, tc.refusal) {
				t.Fatalf("err = %v, want %v", err, tc.refusal)
			}
			if got := d.firstStatus(); got != tc.want {
				t.Fatalf("status = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestASealRefusesACountThatIsNotANumber(t *testing.T) {
	coordinator := &askedCoordinator{}
	_, err := deskOf(t, i18n.English, coordinator).run(fromLead(t), ask(verbSeal, map[string]string{paramExpected: "three"}))
	if !errors.Is(err, errExpectedNumber) {
		t.Fatalf("err = %v, want errExpectedNumber", err)
	}
	if len(coordinator.asked) != 0 {
		t.Fatalf("asked %v, want nothing", coordinator.asked)
	}
}

func TestAVerbNeedsASessionThatCalls(t *testing.T) {
	for name, principal := range map[string]authz.Principal{
		"the operator at a shell": {ID: authz.LocalPrincipal},
		"a member on a device":    authz.DevicePrincipal("member"),
	} {
		for _, asked := range everyVerb() {
			t.Run(name+" "+asked.verb, func(t *testing.T) {
				coordinator := &askedCoordinator{}
				_, err := deskOf(t, i18n.English, coordinator).run(authz.WithPrincipal(t.Context(), principal), asked)
				if !errors.Is(err, errNoCaller) {
					t.Fatalf("err = %v, want errNoCaller", err)
				}
				if len(coordinator.asked) != 0 {
					t.Fatalf("asked %v, want nothing", coordinator.asked)
				}
			})
		}
	}
}

func TestAVerbIsRefusedWhereNoCoordinatorRuns(t *testing.T) {
	errNoneHere := errors.New("no coordinator here")
	for _, asked := range everyVerb() {
		t.Run(asked.verb, func(t *testing.T) {
			d := newDesk(t, i18n.English, func(needs *Needs) {
				needs.Coordinator = func() (Coordinator, error) { return nil, errNoneHere }
			})
			if _, err := d.run(fromLead(t), asked); !errors.Is(err, errNoneHere) {
				t.Fatalf("err = %v, want the refusal of the host", err)
			}
		})
	}
}

func TestEachVerbRunsUnderItsDeclaredBound(t *testing.T) {
	limits := map[string]time.Duration{
		verbDelegate: spawnLimit, verbFanout: spawnLimit, verbRoute: spawnLimit, verbRelay: spawnLimit,
		verbSeal: answerLimit, verbMerge: answerLimit, verbDone: answerLimit,
	}
	for _, asked := range everyVerb() {
		t.Run(asked.verb, func(t *testing.T) {
			coordinator := &askedCoordinator{}
			ctx := context.WithoutCancel(fromLead(t))
			if _, err := deskOf(t, i18n.English, coordinator).run(ctx, asked); err != nil {
				t.Fatal(err)
			}
			limit := limits[asked.verb]
			if coordinator.remaining <= limit-time.Minute || coordinator.remaining > limit {
				t.Fatalf("the coordinator had %v left, want its bound of %v", coordinator.remaining, limit)
			}
		})
	}
}

func TestTheRefusalOfTheCommandIsSaidInTheLanguageAsked(t *testing.T) {
	d := deskOf(t, i18n.English, &askedCoordinator{refusal: &coordination.OrphanedSessionError{Session: "w"}})
	_, err := d.run(fromLead(t), delegation())
	french, _ := clitext.NewMessages().ErrorText(i18n.French, err)
	if !strings.HasPrefix(french, "delegate refusé") || !strings.Contains(french, "herrscher session close w") {
		t.Fatalf("French refusal = %q, want its label then the session left behind", french)
	}
}
