package host

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/coordination"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type spokenSessions struct{ language string }

func (s spokenSessions) FindSession(name string) (state.Session, bool) {
	return state.Session{Name: name, Language: s.language}, true
}

type commandedCoordination struct {
	reg      *cli.Registry
	warnings *strings.Builder
	statuses []string
}

func commandCoordination(t *testing.T, coord *coordination.Coordinator, language string) *commandedCoordination {
	t.Helper()
	commanded := &commandedCoordination{reg: cli.NewRegistry(clitext.NewMessages()), warnings: &strings.Builder{}}
	sessions := newSessionTable(clitext.NewMessages(), nil, nil)
	sessions.notices.bind(func(_ string, event contracts.Event) {
		if event.Text != "" {
			commanded.statuses = append(commanded.statuses, event.Text)
		}
	})
	commands := coordinationCommands(testSessionLeafNames(), fixedLanguageSource(i18n.English), spokenSessions{language}, sessions, commanded.warnings, &coordinatorSlot{coord: coord})
	if err := mountSessionFamily(commanded.reg, commands...); err != nil {
		t.Fatal(err)
	}
	return commanded
}

func (c *commandedCoordination) run(t *testing.T, verb string, input contracts.Input) error {
	t.Helper()
	_, err := c.reg.Run(authz.WithPrincipal(t.Context(), authz.SessionPrincipal("lead")), []string{nsSession, verb}, input)
	return err
}

func delegateInput() contracts.Input {
	return contracts.Input{Args: map[string]string{"agent": "scripter", "task": "lis"}}
}

func TestSessionCoordinationWarnsTheRefusalInTheLog(t *testing.T) {
	tests := []struct {
		name     string
		refuseAt int
		verb     string
		input    contracts.Input
		want     string
	}{
		{
			name:     "delegate",
			refuseAt: 1,
			verb:     "delegate",
			input:    delegateInput(),
			want:     "session \"lead\": delegate refused: coordination: create \"lead-scripter\": no room\n",
		},
		{
			name:     "fanout partial failure",
			refuseAt: 2,
			verb:     "fanout",
			input:    contracts.Input{Args: map[string]string{"agent": "scripter"}, Rest: []string{"lis", "écris"}},
			want:     "session \"lead\": partial fan-out: 1 launched: coordination: create \"lead-scripter\": no room\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			world := newCoordinationWorld(&fakeLifecycle{refuseAt: tt.refuseAt, createErr: errors.New("no room")}, leadSession())
			commanded := commandCoordination(t, world.coordinator(), "en")
			if err := commanded.run(t, tt.verb, tt.input); err == nil {
				t.Fatal("verb succeeded, want a refusal")
			}
			if got := commanded.warnings.String(); got != tt.want {
				t.Fatalf("warnings = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestSessionCoordinationWithoutAWiredCoordinatorIsRefused(t *testing.T) {
	err := commandCoordination(t, nil, "en").run(t, "merge", contracts.Input{Args: map[string]string{"worker": "w"}})
	if !errors.Is(err, errCoordinationNoCoordinator) {
		t.Fatalf("err = %v, want errCoordinationNoCoordinator", err)
	}
}

func requireOrphanNotice(t *testing.T, status, want string) {
	t.Helper()
	if !strings.Contains(status, want) || !strings.HasSuffix(status, "herrscher session close lead-scripter") {
		t.Fatalf("status %q does not carry the whole orphan notice", status)
	}
	if strings.Contains(status, "/secret") {
		t.Fatalf("status %q shows a raw cause", status)
	}
}

func TestDelegateStatusCarriesTheWholeOrphanNoticeAndTheLogItsCause(t *testing.T) {
	tests := []struct{ language, want string }{
		{language: "en", want: `session "lead-scripter" is still running`},
		{language: "fr", want: `la session "lead-scripter" reste en marche`},
	}
	for _, tt := range tests {
		t.Run(tt.language, func(t *testing.T) {
			world := newCoordinationWorld(&fakeLifecycle{closeErr: errors.New("close /secret/path")}, state.Session{Name: "lead", Worktree: "/wt/lead", Approvals: "plan", Vendor: "banyan"})
			gateRegistry(t)
			world.journal.postureErr = errors.New("hook /secret/hook")
			commanded := commandCoordination(t, world.coordinator(), tt.language)
			if err := commanded.run(t, "delegate", delegateInput()); err == nil {
				t.Fatal("the delegation succeeded, want the orphan refusal")
			}
			if len(commanded.statuses) != 1 {
				t.Fatalf("statuses = %q, want one", commanded.statuses)
			}
			requireOrphanNotice(t, commanded.statuses[0], tt.want)
			if !strings.Contains(commanded.warnings.String(), "close /secret/path") {
				t.Fatalf("warnings %q lost why the session was not closed", commanded.warnings)
			}
		})
	}
}

type dispatchingLifecycle struct {
	fakeLifecycle

	h *hub
}

func (d *dispatchingLifecycle) CreateCoordinated(ctx context.Context, spec contracts.CreateSession, vendor, model string) (contracts.Result, error) {
	d.h.dispatchMu.Lock()
	defer d.h.dispatchMu.Unlock()
	return d.fakeLifecycle.CreateCoordinated(ctx, spec, vendor, model)
}

func TestHubDispatchSessionCoordinationAllowsCoordinatorReentry(t *testing.T) {
	h := testHub(t, &hub{messages: clitext.NewMessages(), warnings: io.Discard})
	lifecycle := &dispatchingLifecycle{h: h}
	h.reg = commandCoordination(t, newCoordinationWorld(lifecycle, leadSession()).coordinator(), "en").reg
	ctx := authz.WithPrincipal(WithLocalOperator(t.Context()), authz.SessionPrincipal("lead"))

	done := make(chan error, 1)
	go func() {
		_, err := h.Dispatch(ctx, []string{nsSession, "delegate", "--agent=scripter", "--task=lis"})
		done <- err
	}()

	select {
	case err := <-done:
		if err != nil || lifecycle.created != 1 {
			t.Fatalf("Dispatch err = %v with %d sessions created, want one and no error", err, lifecycle.created)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("session delegate held dispatchMu across coordinator re-entry")
	}
}

func TestTheLeadOfARecordedSessionSpeaksFrenchUnlessItChose(t *testing.T) {
	recorded := coordinatedSessions{recorded: fakeSessions{list: []state.Session{{Name: "unset"}, {Name: "english", Language: "en"}}}}
	all := recorded.All()
	if all[0].Language != i18n.French || all[1].Language != i18n.English {
		t.Fatalf("languages = %v and %v, want French by default and the one chosen", all[0].Language, all[1].Language)
	}
}

func TestAReportReachesItsLeadEvenWhenTheDoneMarkCannotBeSaved(t *testing.T) {
	world := newCoordinationWorld(&fakeLifecycle{}, leadSession(), state.Session{Name: "worker", Parent: "lead", Worktree: "/wt/worker"})
	world.journal.doneErr = errors.New("state is read only")
	if lead, err := world.coordinator().Report(t.Context(), contracts.ReportRequest{FromSession: "worker", Summary: "done"}); err != nil || lead != "lead" {
		t.Fatalf("report = %q, %v, want it delivered to lead", lead, err)
	}
	if events := world.journal.events; len(events) != 2 || events[1] != "done:worker:true" {
		t.Fatalf("events = %q, want the report then the done mark", events)
	}
}

func TestForgettingASessionEmptiesItsCohort(t *testing.T) {
	coord := newCoordinationWorld(&fakeLifecycle{}, leadSession()).coordinator()
	if _, err := coord.Seal(t.Context(), contracts.SealRequest{FromSession: "lead", Expected: 2}); err != nil {
		t.Fatal(err)
	}
	h := testHub(t, &hub{messages: clitext.NewMessages(), warnings: io.Discard, coordinator: coord, live: make(map[string]liveSession), teardownGrace: defaultTeardownGrace})
	h.goDead("lead")
	if view, _ := (coordinationReader{coord}).CoordinationView("lead"); view.Expected != 0 {
		t.Fatalf("the ended session still expects %d reports", view.Expected)
	}
}
