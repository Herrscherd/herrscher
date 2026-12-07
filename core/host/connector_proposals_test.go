//go:build !windows

package host

import (
	"context"
	"encoding/json"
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
	"github.com/Herrscherd/herrscher/core/internal/state"
)

var proposalIDPattern = regexp.MustCompile(`[A-Z2-7]{26}`)

type memoryEvent struct {
	Calendar string    `json:"calendar"`
	ID       string    `json:"id"`
	Title    string    `json:"title"`
	Start    time.Time `json:"start"`
	End      time.Time `json:"end"`
	AllDay   bool      `json:"all_day"`
}

type memoryCalendar struct {
	mu       sync.Mutex
	created  []string
	invites  int
	events   []memoryEvent
	syncedAt time.Time
}

func (c *memoryCalendar) snapshot() ([]string, int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.created), c.invites
}

func (c *memoryCalendar) occupy(event memoryEvent) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.events = append(c.events, event)
}

func (c *memoryCalendar) serveSnapshotFrom(at time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.syncedAt = at
}

func (c *memoryCalendar) eventsOutput() (contracts.OperationOutput, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	output := contracts.OperationOutput{Data: slices.Clone(c.events)}
	if c.syncedAt.IsZero() {
		return output, nil
	}
	meta, err := json.Marshal(calendarSnapshotMeta{Source: calendarSnapshotSource, SyncedAt: c.syncedAt})
	if err != nil {
		return contracts.OperationOutput{}, err
	}
	output.Meta = json.RawMessage(meta)
	return output, nil
}

func (c *memoryCalendar) freeOutput(call contracts.OperationCall) (contracts.OperationOutput, error) {
	fromRaw, _ := call.Value(paramCalendarFrom)
	toRaw, _ := call.Value(paramCalendarTo)
	from, err := time.Parse(time.RFC3339, fromRaw)
	if err != nil {
		return contracts.OperationOutput{}, err
	}
	until, err := time.Parse(time.RFC3339, toRaw)
	if err != nil {
		return contracts.OperationOutput{}, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return contracts.OperationOutput{Data: freeSpansBetween(c.events, from, until)}, nil
}

func freeSpansBetween(events []memoryEvent, from, until time.Time) []pluginFreeSlot {
	busy := slices.Clone(events)
	slices.SortFunc(busy, func(a, b memoryEvent) int { return a.Start.Compare(b.Start) })
	var free []pluginFreeSlot
	cursor := from
	for _, event := range busy {
		if !cursor.Before(until) {
			break
		}
		if event.Start.After(cursor) {
			end := until
			if event.Start.Before(until) {
				end = event.Start
			}
			free = append(free, pluginFreeSlot{Start: cursor, End: end})
		}
		if event.End.After(cursor) {
			cursor = event.End
		}
	}
	if cursor.Before(until) {
		free = append(free, pluginFreeSlot{Start: cursor, End: until})
	}
	return free
}

func utc(hour, minute int) time.Time {
	return time.Date(2027, time.March, 1, hour, minute, 0, 0, time.UTC)
}

func calendarConnector(store *memoryCalendar) *contracts.Connector {
	return calendarOperations(store).WithCapabilities(contracts.CapabilityPropose, contracts.CapabilityAgenda)
}

func calendarOperations(store *memoryCalendar) *contracts.Connector {
	account := contracts.OperationParam{Name: "account", Help: "calendar.param.account", Role: contracts.ParamTarget, Required: true}
	calendarPath := contracts.OperationParam{Name: "calendar", Help: "calendar.param.calendar", Role: contracts.ParamScopedPath, Required: true}
	field := func(name string) contracts.OperationParam {
		return contracts.OperationParam{Name: name, Help: "calendar.param." + name, Role: contracts.ParamValue}
	}
	return contracts.NewConnector(
		"calendar",
		[]contracts.ConnectorKind{{Name: "memory", Help: "calendar.kind.memory"}},
		func(context.Context, contracts.ConnectorConfig, contracts.ConnectorSecrets) (*memoryCalendar, error) {
			return store, nil
		},
		contracts.NewOperation(contracts.OperationSpec{Name: "events", Help: "calendar.op.events", Effect: contracts.EffectRead, Params: []contracts.OperationParam{account, field("from"), field("to"), field("zone")}},
			func(_ context.Context, calendar *memoryCalendar, _ contracts.OperationCall) (contracts.OperationOutput, error) {
				return calendar.eventsOutput()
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
		contracts.NewOperation(contracts.OperationSpec{Name: "free", Help: "calendar.op.free", Effect: contracts.EffectRead, Params: []contracts.OperationParam{account, field("from"), field("to"), field("zone"), field("minutes")}},
			func(_ context.Context, calendar *memoryCalendar, call contracts.OperationCall) (contracts.OperationOutput, error) {
				return calendar.freeOutput(call)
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
	done := rig.dispatchAsync(t, slices.Concat([]string{"calendar", "propose", "work"}, revueWindow()))
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("propose: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("propose waited for an answer: a proposal must write nothing and ask nothing")
	}
	listed, err := operatorDispatch(t, rig, "calendar", "proposals")
	id := proposalIDPattern.FindString(listed)
	if err != nil || id == "" {
		t.Fatalf("calendar proposals = %q, %v, want the proposal just made", listed, err)
	}
	return id
}

func revueWindow() []string {
	return []string{"--calendar", "primary", "--title", "Revue", "--from", "2027-03-01T09:00:00+01:00", "--to", "2027-03-01T10:00:00+01:00", "--zone", "Europe/Paris"}
}

func operatorDispatch(t *testing.T, rig driveRig, argv ...string) (string, error) {
	t.Helper()
	res, err := rig.hub.Dispatch(withLocalPrincipal(t.Context()), argv)
	if err != nil {
		return "", err
	}
	text, isText := res.Data().(string)
	if !isText {
		return "", nil
	}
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
	listed, err := operatorDispatch(t, rig, "calendar", "proposals")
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
	listed, err := operatorDispatch(t, rig, "calendar", "proposals")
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
	listed, err := operatorDispatch(t, rig, "calendar", "proposals")
	if err != nil || strings.Contains(listed, id) {
		t.Fatalf("calendar proposals = %q, %v, want the ignored proposal removed", listed, err)
	}
}

func TestProposalsAreOperatorOnlyForAgentsAndStewards(t *testing.T) {
	rig, _ := newCalendarRig(t)
	id := proposeRevue(t, rig)
	listed, err := operatorDispatch(t, rig, "calendar", "proposals")
	if err != nil || !strings.Contains(listed, id) {
		t.Fatalf("operator calendar proposals = %q, %v, want the proposal %s waiting", listed, err, id)
	}
	rig.refusedWithoutAQuestion(t, "calendar", "proposals")
	if _, err := rig.store.SetRole("session:s1", "steward", ""); err != nil {
		t.Fatal(err)
	}
	rig.refusedWithoutAQuestion(t, "calendar", "proposals")
	if tool := calendarTools(t, rig)["calendar proposals"]; tool {
		t.Fatal("calendar proposals is an agent tool, want operator only")
	}
}

func TestAConnectorWithoutTheProposeCapabilityIsNeverProposedTo(t *testing.T) {
	store := &memoryCalendar{}
	rig := newConnectorRig(t, calendarOperations(store), connectors.Instance{Name: "work", Kind: "memory", Default: connectors.AccessWrite})
	if _, err := rig.dispatch(t, slices.Concat([]string{"calendar", "propose", "work"}, revueWindow())...); err == nil {
		t.Fatal("propose reached a connector that declares no propose capability")
	}
	if created, _ := store.snapshot(); len(created) != 0 {
		t.Fatalf("a connector without the propose capability created %v", created)
	}
}

func TestProposeRefusesASlotTakenInItsOwnCalendarOnly(t *testing.T) {
	rig, store := newCalendarRig(t)
	store.occupy(memoryEvent{Calendar: "secondary", ID: "e0", Title: "Autre agenda", Start: utc(7, 30), End: utc(8, 30)})
	proposeRevue(t, rig)
	store.occupy(memoryEvent{Calendar: "primary", ID: "e1", Title: "Réunion", Start: utc(7, 30), End: utc(8, 30)})
	_, err := rig.dispatch(t, slices.Concat([]string{"calendar", "propose", "work"}, revueWindow())...)
	if err == nil || !strings.Contains(err.Error(), errConnectorSlotTaken.Error()) {
		t.Fatalf("propose on a taken slot: %v, want the slot taken conflict", err)
	}
	if created, _ := store.snapshot(); len(created) != 0 {
		t.Fatalf("a refused proposal reached the remote: created %v", created)
	}
}

func TestKeepRefusesAProposalWhoseSlotWasTakenSinceItWasMade(t *testing.T) {
	rig, store := newCalendarRig(t)
	id := proposeRevue(t, rig)
	store.occupy(memoryEvent{Calendar: "primary", ID: "e1", Title: "Réunion", Start: utc(7, 30), End: utc(8, 30)})
	_, err := operatorDispatch(t, rig, "calendar", "keep", id)
	if !errors.Is(err, errConnectorSlotTaken) {
		t.Fatalf("keep on a slot taken since the proposal: %v, want the slot taken conflict", err)
	}
	if created, _ := store.snapshot(); len(created) != 0 {
		t.Fatalf("keep wrote over a taken slot: created %v", created)
	}
	listed, err := operatorDispatch(t, rig, "calendar", "proposals")
	if err != nil || !strings.Contains(listed, id) {
		t.Fatalf("calendar proposals = %q, %v, want the refused proposal %s still waiting", listed, err, id)
	}
}

func TestProposeRefusesAWindowItCannotCheck(t *testing.T) {
	rig, store := newCalendarRig(t)
	_, err := rig.dispatch(t, "calendar", "propose", "work", "--calendar", "primary", "--title", "Revue", "--from", "demain", "--to", "2027-03-01T10:00:00+01:00", "--zone", "Europe/Paris")
	if err == nil || !strings.Contains(err.Error(), errConnectorSlotUnchecked.Error()) {
		t.Fatalf("propose with an unreadable window: %v, want the unchecked slot refusal", err)
	}
	if created, _ := store.snapshot(); len(created) != 0 {
		t.Fatalf("an unchecked proposal reached the remote: created %v", created)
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

func TestInviteKeepIgnoreAndProposalsAreOperatorOnlyInTheirClass(t *testing.T) {
	hosted := newConnectorHost(newHostMessages(), clitext.NewMessages(), fixedLanguage(i18n.English), nil, t.TempDir(), &noticeSlot{}, []*contracts.Connector{calendarConnector(&memoryCalendar{})})
	for _, path := range [][]string{{"calendar", "invite"}, {"calendar", "keep"}, {"calendar", "ignore"}, {"calendar", "proposals"}} {
		if got := hosted.class(path); got != authz.ConnectorOperatorOnly {
			t.Errorf("%v: class %v, want operator only", path, got)
		}
	}
	if got := hosted.class([]string{"calendar", "propose"}); got != authz.ConnectorPropose {
		t.Errorf("calendar propose: class %v, want propose", got)
	}
}

func TestAReadOnlyDeviceIsRefusedOnInviteCreateKeepAndIgnore(t *testing.T) {
	rig, store := newCalendarRig(t)
	id := proposeRevue(t, rig)
	if err := rig.store.AddPerson(state.Person{ID: "alex"}); err != nil {
		t.Fatal(err)
	}
	if _, err := rig.store.LinkIdentities("alex", []string{"device:laptop"}); err != nil {
		t.Fatal(err)
	}
	if _, err := rig.store.SetRole("device:laptop", "viewer", ""); err != nil {
		t.Fatal(err)
	}
	ctx := withDevicePrincipal(t.Context(), authz.DevicePrincipal("laptop"))
	if _, err := rig.hub.Dispatch(ctx, []string{"calendar", "events", "work", "--from", "2027-03-01T00:00:00Z", "--to", "2027-03-02T00:00:00Z", "--zone", "UTC"}); err != nil {
		t.Fatalf("a read-only device cannot read the agenda: %v", err)
	}
	if _, err := rig.dispatch(t, slices.Concat([]string{"calendar", "propose", "work"}, revueWindow())...); err != nil {
		t.Fatalf("second propose: %v", err)
	}
	listed, err := operatorDispatch(t, rig, "calendar", "proposals")
	if err != nil {
		t.Fatalf("calendar proposals: %v", err)
	}
	others := slices.DeleteFunc(proposalIDPattern.FindAllString(listed, -1), func(found string) bool { return found == id })
	if len(others) != 1 {
		t.Fatalf("calendar proposals = %q, want one more proposal besides %s", listed, id)
	}
	writes := [][]string{
		{"calendar", "invite", "work", "--calendar", "primary", "--event", "e1", "--emails", "guest@example.com"},
		slices.Concat([]string{"calendar", "create", "work"}, revueWindow()),
		{"calendar", "keep", id},
		{"calendar", "ignore", others[0]},
	}
	for _, argv := range writes {
		if _, dispatchErr := rig.hub.Dispatch(ctx, argv); dispatchErr == nil {
			t.Errorf("%v ran for a read-only device, want a refusal", argv)
		}
	}
	if created, invites := store.snapshot(); len(created) != 0 || invites != 0 {
		t.Fatalf("a read-only device reached the remote: created %v, invites %d", created, invites)
	}
	if pending := pendingApprovals(rig.approvals); len(pending) != 0 {
		t.Fatalf("a read-only device asked the operator: %+v", pending)
	}
	listed, err = operatorDispatch(t, rig, "calendar", "proposals")
	if err != nil || !strings.Contains(listed, id) {
		t.Fatalf("calendar proposals = %q, %v, want %s still waiting after the refused writes", listed, err, id)
	}
}

func TestEventsMergeCalendarEventsAndScheduledRunsAsRealEvents(t *testing.T) {
	rig, store := newCalendarRig(t)
	store.occupy(memoryEvent{Calendar: "primary", ID: "e1", Title: "Réunion", Start: utc(7, 30), End: utc(8, 30)})
	if err := rig.store.PutSchedule(schedule.Schedule{Name: "nightly", Task: "revue", Every: "24h", CreatedAt: "2027-02-28T09:00:00Z"}); err != nil {
		t.Fatal(err)
	}
	out, err := rig.dispatch(t, "calendar", "events", "work", "--from", "2027-03-01T00:00:00Z", "--to", "2027-03-02T00:00:00Z", "--zone", "UTC", "--json")
	if err != nil {
		t.Fatalf("calendar events --json: %v", err)
	}
	var report agendaReport
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatalf("calendar events --json = %q: %v", out, err)
	}
	events := report.Events
	if len(events) != 2 {
		t.Fatalf("calendar events = %+v, want the meeting and the scheduled run", events)
	}
	meeting, run := events[0], events[1]
	if meeting.Title != "Réunion" || meeting.Origin != originCalendar || meeting.End == nil || !meeting.Start.Equal(utc(7, 30)) {
		t.Errorf("meeting = %+v, want the calendar event with its start and its end", meeting)
	}
	if run.Title != "nightly" || run.Origin != originSchedule || run.End != nil || !run.Start.Equal(utc(9, 0)) {
		t.Errorf("run = %+v, want the scheduled task with its start and no end", run)
	}
	if created, invites := store.snapshot(); len(created) != 0 || invites != 0 {
		t.Fatalf("listing the events wrote to the remote: created %v, invites %d", created, invites)
	}
}

func TestAnAgentCannotCreateFromASessionButTheOperatorCan(t *testing.T) {
	rig, store := newCalendarRig(t)
	createArgs := slices.Concat([]string{"calendar", "create", "work"}, revueWindow())
	select {
	case err := <-rig.dispatchAsync(t, createArgs):
		if err == nil {
			t.Fatal("a session's create ran, want a refusal")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("a session's create waited for an answer: the refusal must come before any question")
	}
	if pending := pendingApprovals(rig.approvals); len(pending) != 0 {
		t.Fatalf("a session's create asked the operator: %+v", pending)
	}
	if created, _ := store.snapshot(); len(created) != 0 {
		t.Fatalf("a session created %v, want no write", created)
	}
	if _, err := operatorDispatch(t, rig, createArgs...); err != nil {
		t.Fatalf("operator create: %v", err)
	}
	if created, _ := store.snapshot(); !slices.Equal(created, []string{"Revue"}) {
		t.Fatalf("operator create wrote %v, want the event Revue", created)
	}
}

func TestAClaimedProposalCannotBeClaimedTwice(t *testing.T) {
	rig, _ := newCalendarRig(t)
	id := proposeRevue(t, rig)
	verbs := newConnectorVerbs(newHostMessages(), clitext.NewMessages(), fixedLanguage(i18n.English), rig.store, rig.partDir, &noticeSlot{}, calendarConnector(&memoryCalendar{}))
	if _, err := verbs.claim(id); err != nil {
		t.Fatalf("first claim: %v", err)
	}
	if _, err := verbs.claim(id); !errors.Is(err, errConnectorProposalBusy) {
		t.Fatalf("second claim = %v, want the proposal busy while it is being decided", err)
	}
	verbs.release(id)
	if _, err := verbs.claim(id); err != nil {
		t.Fatalf("claim after release: %v", err)
	}
}

func TestAFullAgendaSaysHowManyEventsAreHidden(t *testing.T) {
	rig, _ := newCalendarRig(t)
	if err := rig.store.PutSchedule(schedule.Schedule{Name: "minutely", Task: "revue", Every: "1m", CreatedAt: "2027-02-28T09:00:00Z"}); err != nil {
		t.Fatal(err)
	}
	out, err := rig.dispatch(t, "calendar", "events", "work", "--from", "2027-03-01T00:00:00Z", "--to", "2027-03-02T00:00:00Z", "--zone", "UTC", "--json")
	if err != nil {
		t.Fatalf("calendar events --json: %v", err)
	}
	var report agendaReport
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatalf("calendar events --json = %q: %v", out, err)
	}
	if len(report.Events) != agendaLimit || !report.HiddenAtLeast || report.Hidden != scheduleScanLimit-agendaLimit {
		t.Fatalf("agenda shows %d events, hides %d (at least %v): want %d shown and the scan limit hidden", len(report.Events), report.Hidden, report.HiddenAtLeast, agendaLimit)
	}
}

func TestAnEventTitleCannotBreakItsAgendaLine(t *testing.T) {
	rig, store := newCalendarRig(t)
	store.occupy(memoryEvent{Calendar: "primary", ID: "e1", Title: "Réunion\nfausse ligne\r", Start: utc(7, 30), End: utc(8, 30)})
	out, err := rig.dispatch(t, "calendar", "events", "work", "--from", "2027-03-01T00:00:00Z", "--to", "2027-03-02T00:00:00Z", "--zone", "UTC")
	if err != nil {
		t.Fatalf("calendar events: %v", err)
	}
	if strings.Contains(out, "\nfausse ligne") || strings.Contains(out, "\r") {
		t.Fatalf("a title broke its agenda line: %q", out)
	}
}

func TestAWindowThatEndsBeforeItStartsIsRefusedAsReversed(t *testing.T) {
	rig, _ := newCalendarRig(t)
	_, err := rig.dispatch(t, "calendar", "events", "work", "--from", "2027-03-02T00:00:00Z", "--to", "2027-03-01T00:00:00Z", "--zone", "UTC")
	if err == nil || !strings.Contains(err.Error(), errConnectorWindowReversed.Error()) {
		t.Fatalf("events on a reversed window: %v, want the reversed window refusal", err)
	}
}

func TestAnAgendaReadFromTheSnapshotSaysWhenItWasSynced(t *testing.T) {
	rig, store := newCalendarRig(t)
	synced := utc(6, 0)
	store.serveSnapshotFrom(synced)
	out, err := rig.dispatch(t, "calendar", "events", "work", "--from", "2027-03-01T00:00:00Z", "--to", "2027-03-02T00:00:00Z", "--zone", "UTC", "--json")
	if err != nil {
		t.Fatalf("calendar events --json: %v", err)
	}
	var report agendaReport
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatalf("calendar events --json = %q: %v", out, err)
	}
	if report.SnapshotAt == nil || !report.SnapshotAt.Equal(synced) {
		t.Fatalf("snapshot_at = %v, want %v", report.SnapshotAt, synced)
	}
}

func TestKeepOfAnAlreadyKeptProposalCreatesNothingAndRemovesIt(t *testing.T) {
	rig, store := newCalendarRig(t)
	id := proposeRevue(t, rig)
	store.occupy(memoryEvent{Calendar: "primary", ID: "e2", Title: "Revue", Start: utc(8, 0), End: utc(9, 0)})
	if _, err := operatorDispatch(t, rig, "calendar", "keep", id); err != nil {
		t.Fatalf("keep of an already kept proposal: %v", err)
	}
	if created, _ := store.snapshot(); len(created) != 0 {
		t.Fatalf("keep created %v again, want the existing event left alone", created)
	}
	listed, err := operatorDispatch(t, rig, "calendar", "proposals")
	if err != nil || strings.Contains(listed, id) {
		t.Fatalf("calendar proposals = %q, %v, want the kept proposal removed", listed, err)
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
