//go:build !windows

package host

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/schedule"
)

var proposalIDPattern = regexp.MustCompile(`[A-Z2-7]{26}`)

type memoryCalendar struct {
	mu      sync.Mutex
	created []string
	invites int
}

func (c *memoryCalendar) snapshot() ([]string, int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.created), c.invites
}

func calendarConnector(store *memoryCalendar) *contracts.Connector {
	account := contracts.OperationParam{Name: "account", Help: "calendar.param.account", Role: contracts.ParamTarget, Required: true}
	calendarPath := contracts.OperationParam{Name: "calendar", Help: "calendar.param.calendar", Role: contracts.ParamScopedPath, Required: true}
	field := func(name string) contracts.OperationParam {
		return contracts.OperationParam{Name: name, Help: "calendar.param." + name, Role: contracts.ParamValue}
	}
	return contracts.NewConnector("calendar",
		[]contracts.ConnectorKind{{Name: "memory", Help: "calendar.kind.memory"}},
		func(context.Context, contracts.ConnectorConfig, contracts.ConnectorSecrets) (*memoryCalendar, error) {
			return store, nil
		},
		contracts.NewOperation(contracts.OperationSpec{Name: "events", Help: "calendar.op.events", Effect: contracts.EffectRead, Params: []contracts.OperationParam{account, field("from"), field("to"), field("zone")}},
			func(context.Context, *memoryCalendar, contracts.OperationCall) (contracts.OperationOutput, error) {
				return contracts.OperationOutput{Data: "no event"}, nil
			}),
		contracts.NewOperation(contracts.OperationSpec{Name: "create", Help: "calendar.op.create", Effect: contracts.EffectWrite, Params: []contracts.OperationParam{account, calendarPath, field("title"), field("from"), field("to"), field("zone")}},
			func(_ context.Context, calendar *memoryCalendar, call contracts.OperationCall) (contracts.OperationOutput, error) {
				title, _ := call.Value("title")
				calendar.mu.Lock()
				defer calendar.mu.Unlock()
				calendar.created = append(calendar.created, title)
				return contracts.OperationOutput{}, nil
			}),
		contracts.NewOperation(contracts.OperationSpec{Name: "invite", Help: "calendar.op.invite", Effect: contracts.EffectAdmin, Params: []contracts.OperationParam{account, field("calendar"), field("event"), field("emails")}},
			func(_ context.Context, calendar *memoryCalendar, _ contracts.OperationCall) (contracts.OperationOutput, error) {
				calendar.mu.Lock()
				defer calendar.mu.Unlock()
				calendar.invites++
				return contracts.OperationOutput{}, nil
			}),
	)
}

func newCalendarRig(t *testing.T) (driveRig, *memoryCalendar) {
	t.Helper()
	store := &memoryCalendar{}
	return newConnectorRig(t, calendarConnector(store), connectors.Instance{Name: "work", Kind: "memory", Default: connectors.AccessWrite}), store
}

func proposeRevue(t *testing.T, rig driveRig) string {
	t.Helper()
	done := rig.dispatchAsync(t, []string{"calendar", "propose", "work", "--calendar", "primary", "--title", "Revue", "--from", "2027-03-01T09:00:00+01:00", "--to", "2027-03-01T10:00:00+01:00", "--zone", "Europe/Paris"})
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("propose: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("propose waited for an answer: a proposal must write nothing and ask nothing")
	}
	listed, err := rig.dispatch(t, "calendar", "proposals")
	id := proposalIDPattern.FindString(listed)
	if err != nil || id == "" {
		t.Fatalf("calendar proposals = %q, %v, want the proposal just made", listed, err)
	}
	return id
}

func operatorDispatch(t *testing.T, rig driveRig, argv ...string) (string, error) {
	t.Helper()
	result, err := rig.hub.Dispatch(withLocalPrincipal(t.Context()), argv)
	if err != nil {
		return "", err
	}
	text, _ := result.Data().(string)
	return text, nil
}

func calendarTools(t *testing.T, rig driveRig) map[string]bool {
	t.Helper()
	specs, err := rig.hub.reg.Specs(i18n.English)
	if err != nil && !errors.Is(err, clitext.ErrUndeclaredKey) {
		t.Fatal(err)
	}
	tools := make(map[string]bool)
	for _, spec := range specs {
		if spec.Path[0] == "calendar" {
			tools[strings.Join(spec.Path, " ")] = spec.Tool
		}
	}
	return tools
}

func TestAProposalWritesNothingAndAsksTheOperatorNothing(t *testing.T) {
	rig, store := newCalendarRig(t)
	id := proposeRevue(t, rig)
	if pending := pendingApprovals(rig.approvals); len(pending) != 0 {
		t.Fatalf("a proposal asked the operator: %+v", pending)
	}
	if created, invites := store.snapshot(); len(created) != 0 || invites != 0 {
		t.Fatalf("a proposal reached the remote: created %v, invites %d", created, invites)
	}
	listed, err := rig.dispatch(t, "calendar", "proposals")
	if err != nil || !strings.Contains(listed, id) || !strings.Contains(listed, "title=Revue") {
		t.Fatalf("calendar proposals = %q, %v, want the waiting proposal %s", listed, err, id)
	}
}

func TestKeepRunsTheProposalAsTheOperatorWithoutInviteesAndRemovesIt(t *testing.T) {
	rig, store := newCalendarRig(t)
	id := proposeRevue(t, rig)
	rig.refusedWithoutAQuestion(t, "calendar", "keep", id)
	if _, err := operatorDispatch(t, rig, "calendar", "keep", id); err != nil {
		t.Fatalf("keep: %v", err)
	}
	created, invites := store.snapshot()
	if !slices.Equal(created, []string{"Revue"}) || invites != 0 {
		t.Fatalf("keep created %v and invited %d, want the event Revue and no invitation", created, invites)
	}
	listed, err := rig.dispatch(t, "calendar", "proposals")
	if err != nil || strings.Contains(listed, id) {
		t.Fatalf("calendar proposals = %q, %v, want the kept proposal removed", listed, err)
	}
}

func TestIgnoreRemovesAProposalWithoutWritingAndAnAgentMayNotIgnoreIt(t *testing.T) {
	rig, store := newCalendarRig(t)
	id := proposeRevue(t, rig)
	rig.refusedWithoutAQuestion(t, "calendar", "ignore", id)
	if _, err := operatorDispatch(t, rig, "calendar", "ignore", id); err != nil {
		t.Fatalf("ignore: %v", err)
	}
	if created, invites := store.snapshot(); len(created) != 0 || invites != 0 {
		t.Fatalf("ignore reached the remote: created %v, invites %d", created, invites)
	}
	listed, err := rig.dispatch(t, "calendar", "proposals")
	if err != nil || strings.Contains(listed, id) {
		t.Fatalf("calendar proposals = %q, %v, want the ignored proposal removed", listed, err)
	}
}

func TestInviteIsNeverAskedAndNeverReachesTheRemoteFromASession(t *testing.T) {
	rig, store := newCalendarRig(t)
	inviteArgs := []string{"calendar", "invite", "work", "--calendar", "primary", "--event", "e1", "--emails", "guest@example.com"}
	rig.refusedWithoutAQuestion(t, inviteArgs...)
	if _, err := rig.store.SetRole("session:s1", "steward", ""); err != nil {
		t.Fatal(err)
	}
	rig.refusedWithoutAQuestion(t, inviteArgs...)
	if _, invites := store.snapshot(); invites != 0 {
		t.Fatalf("a session invited %d guests", invites)
	}
	tools := calendarTools(t, rig)
	if tool, declared := tools["calendar invite"]; !declared || tool {
		t.Fatalf("calendar invite: declared %v, agent tool %v, want declared and never an agent tool", declared, tool)
	}
}

func TestInviteKeepAndIgnoreAreOperatorOnlyInTheirClass(t *testing.T) {
	hosted := newConnectorHost(clitext.NewMessages(), fixedLanguage(i18n.English), nil, t.TempDir(), &noticeSlot{}, []*contracts.Connector{calendarConnector(&memoryCalendar{})})
	for _, path := range [][]string{{"calendar", "invite"}, {"calendar", "keep"}, {"calendar", "ignore"}} {
		if got := hosted.class(path); got != authz.ConnectorOperatorOnly {
			t.Errorf("%v: class %v, want operator only", path, got)
		}
	}
	if got := hosted.class([]string{"calendar", "propose"}); got != authz.ConnectorPropose {
		t.Errorf("calendar propose: class %v, want propose", got)
	}
}

func TestEventsListsScheduledRunsWithoutAnyRemoteWrite(t *testing.T) {
	rig, store := newCalendarRig(t)
	for _, sched := range []schedule.Schedule{
		{Name: "nightly", Task: "revue", Every: "24h", CreatedAt: "2027-02-28T09:00:00Z"},
		{Name: "muted", Task: "revue", Every: "24h", CreatedAt: "2027-02-28T09:00:00Z", Paused: true},
	} {
		if err := rig.store.PutSchedule(sched); err != nil {
			t.Fatal(err)
		}
	}
	out, err := rig.dispatch(t, "calendar", "events", "work", "--from", "2027-03-01T00:00:00Z", "--to", "2027-03-03T00:00:00Z", "--zone", "UTC")
	if err != nil {
		t.Fatalf("calendar events: %v", err)
	}
	for _, want := range []string{"nightly", "2027-03-01T09:00:00Z", "2027-03-02T09:00:00Z"} {
		if !strings.Contains(out, want) {
			t.Errorf("calendar events = %q, want it to mention %q", out, want)
		}
	}
	if strings.Contains(out, "2027-03-03") || strings.Contains(out, "2027-02-28") {
		t.Errorf("calendar events lists a run outside the window: %q", out)
	}
	if strings.Contains(out, "muted") {
		t.Errorf("calendar events lists a paused schedule: %q", out)
	}
	if created, invites := store.snapshot(); len(created) != 0 || invites != 0 {
		t.Fatalf("listing the events wrote to the remote: created %v, invites %d", created, invites)
	}
}
