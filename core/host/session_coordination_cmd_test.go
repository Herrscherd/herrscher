package host

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type coordinationNotices struct {
	mu     sync.Mutex
	events []contracts.Event
}

func (r *coordinationNotices) notices() *sessionNotices {
	return &sessionNotices{publish: func(_ string, event contracts.Event) {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.events = append(r.events, event)
	}}
}

func (r *coordinationNotices) all() []contracts.Event {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.events)
}

type coordinationHarness struct {
	reg      *cli.Registry
	events   *coordinationNotices
	warnings *strings.Builder
	mergeMu  *ctxMutex
}

func newCoordinationHarness(t *testing.T, coord contracts.Coordinator, sessions sessionFinder, operator languageSource) coordinationHarness {
	t.Helper()
	events := &coordinationNotices{}
	warnings := &strings.Builder{}
	mergeMu := &ctxMutex{}
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := mountSessionFamily(reg, sessionCoordinationLeaves(testSessionLeafNames(), newHostMessages(), clitext.NewMessages(), sessions, operator, events.notices(), warnings, &coordinatorSlot{coord: coord}, mergeMu)...); err != nil {
		t.Fatal(err)
	}
	return coordinationHarness{reg: reg, events: events, warnings: warnings, mergeMu: mergeMu}
}

func (h coordinationHarness) ctx(t *testing.T) context.Context {
	t.Helper()
	return context.WithValue(t.Context(), corePrincipalKey{}, authz.SessionPrincipal("lead"))
}

func coordinationRegistry(t *testing.T, coord contracts.Coordinator) (*cli.Registry, context.Context) {
	t.Helper()
	h := newCoordinationHarness(t, coord, nil, fixedLanguageSource(i18n.English))
	return h.reg, h.ctx(t)
}

type frenchCallerSessions struct{}

func (frenchCallerSessions) FindSession(name string) (state.Session, bool) {
	return state.Session{Name: name, Language: "fr"}, true
}

type failingCoord struct {
	*recordingCoord

	spawned []string
	err     error
}

func (f failingCoord) Delegate(context.Context, contracts.DelegateRequest) (string, error) {
	return "", f.err
}

func (f failingCoord) FanOut(context.Context, contracts.FanOutRequest) ([]string, error) {
	return f.spawned, f.err
}

func (f failingCoord) Route(context.Context, contracts.RouteRequest) (string, string, error) {
	return "", "", f.err
}

func (f failingCoord) Seal(context.Context, contracts.SealRequest) (string, error) {
	return "", f.err
}

func (f failingCoord) Merge(context.Context, contracts.MergeRequest) (string, error) {
	return "", f.err
}

func (f failingCoord) Report(context.Context, contracts.ReportRequest) (string, error) {
	return "", f.err
}

func (f failingCoord) Handoff(context.Context, contracts.HandoffRequest) (string, error) {
	return "", f.err
}

type overlapMergeCoord struct {
	*recordingCoord

	active atomic.Int32
	peak   atomic.Int32
}

func (o *overlapMergeCoord) Merge(context.Context, contracts.MergeRequest) (string, error) {
	now := o.active.Add(1)
	defer o.active.Add(-1)
	for peak := o.peak.Load(); now > peak; peak = o.peak.Load() {
		if o.peak.CompareAndSwap(peak, now) {
			break
		}
	}
	time.Sleep(20 * time.Millisecond)
	return "lead", nil
}

func TestSessionDelegateForwardsTheCallerAndReportsTheWorker(t *testing.T) {
	rc := &recordingCoord{}
	reg, ctx := coordinationRegistry(t, rc)
	res, err := reg.Run(ctx, []string{nsSession, verbDelegate}, contracts.Input{Args: map[string]string{paramAgent: "scripter", paramTask: "lis le dépôt", paramRole: "research"}})
	if err != nil {
		t.Fatal(err)
	}
	want := contracts.DelegateRequest{FromSession: "lead", ToAgent: "scripter", Task: "lis le dépôt", Role: "research"}
	if len(rc.delegates) != 1 || rc.delegates[0] != want {
		t.Fatalf("Delegate requests = %+v, want [%+v]", rc.delegates, want)
	}
	reply, isText := renderedOK(res, false)
	if !isText || !strings.Contains(reply, "scripter-w") {
		t.Fatalf("reply = %q, want the worker session named", reply)
	}
}

func TestSessionDelegateReportsInTheCallerLanguage(t *testing.T) {
	h := newCoordinationHarness(t, &recordingCoord{}, frenchCallerSessions{}, fixedLanguageSource(i18n.English))
	res, err := h.reg.Run(h.ctx(t), []string{nsSession, verbDelegate}, contracts.Input{Args: map[string]string{paramAgent: "scripter", paramTask: "lis le dépôt"}})
	if err != nil {
		t.Fatal(err)
	}
	if reply, ok := renderedOK(res, false); !ok || reply != "routé vers scripter : scripter-w" {
		t.Fatalf("reply = %q, want the French success text of the caller session", reply)
	}
}

func TestSessionCoordinationPublishesTheCommandEvents(t *testing.T) {
	orphan := &orphanedSessionError{messages: newHostMessages(), Session: "w", rollback: errors.New("rollback refused")}
	tests := []struct {
		name    string
		coord   contracts.Coordinator
		verb    string
		input   contracts.Input
		wantErr bool
		want    []contracts.Event
	}{
		{
			name:  "delegate success publishes only the delegated outcome",
			coord: &recordingCoord{},
			verb:  verbDelegate,
			input: contracts.Input{Args: map[string]string{paramAgent: "scripter", paramTask: "t"}},
			want: []contracts.Event{coordinationEvent(contracts.CoordinationEvent{
				Kind: "delegated", SourceSession: "lead", TargetSession: "scripter-w", Agent: "scripter",
			})},
		},
		{
			name:    "delegate failure publishes the refusal and delegate_failed",
			coord:   failingCoord{recordingCoord: &recordingCoord{}, err: errors.New("no agent")},
			verb:    verbDelegate,
			input:   contracts.Input{Args: map[string]string{paramAgent: "scripter", paramTask: "t"}},
			wantErr: true,
			want: []contracts.Event{
				statusEvent("delegate refused"),
				coordinationEvent(contracts.CoordinationEvent{Kind: "delegate_failed", SourceSession: "lead", Agent: "scripter", Summary: "delegate refused"}),
			},
		},
		{
			name:  "fanout success publishes the launched status",
			coord: &recordingCoord{},
			verb:  verbFanout,
			input: contracts.Input{Args: map[string]string{paramAgent: "scripter"}, Rest: []string{"module A", "module B"}},
			want:  []contracts.Event{statusEvent("cohort launched: 2 workers (scripter-w, scripter-w)")},
		},
		{
			name:    "fanout partial failure publishes the partial status",
			coord:   failingCoord{recordingCoord: &recordingCoord{}, spawned: []string{"scripter-w"}, err: errors.New("boom")},
			verb:    verbFanout,
			input:   contracts.Input{Args: map[string]string{paramAgent: "scripter"}, Rest: []string{"module A", "module B"}},
			wantErr: true,
			want:    []contracts.Event{statusEvent("partial fan-out: 1 launched")},
		},
		{
			name:    "fanout partial failure with an orphan publishes the orphan partial status",
			coord:   failingCoord{recordingCoord: &recordingCoord{}, spawned: []string{"scripter-w"}, err: orphan},
			verb:    verbFanout,
			input:   contracts.Input{Args: map[string]string{paramAgent: "scripter"}, Rest: []string{"module A", "module B"}},
			wantErr: true,
			want:    []contracts.Event{statusEvent(`partial fan-out: 1 launched, then session "w" is still running: its seeding timed out and its rollback failed. Close it by hand with herrscher session close w`)},
		},
		{
			name:  "route success publishes the routed status",
			coord: &recordingCoord{},
			verb:  verbRoute,
			input: contracts.Input{Args: map[string]string{paramTask: "t"}},
			want:  []contracts.Event{statusEvent("routed to netter: lead-netter")},
		},
		{
			name:    "route failure publishes the refusal",
			coord:   failingCoord{recordingCoord: &recordingCoord{}, err: errors.New("no route")},
			verb:    verbRoute,
			input:   contracts.Input{Args: map[string]string{paramTask: "t"}},
			wantErr: true,
			want:    []contracts.Event{statusEvent("route refused")},
		},
		{
			name:  "seal success publishes the sealed status",
			coord: &recordingCoord{},
			verb:  verbSeal,
			input: contracts.Input{Args: map[string]string{paramExpect: "3"}},
			want:  []contracts.Event{statusEvent("cohort sealed at 3")},
		},
		{
			name:    "seal failure with an orphan publishes the orphan notice",
			coord:   failingCoord{recordingCoord: &recordingCoord{}, err: orphan},
			verb:    verbSeal,
			input:   contracts.Input{Args: map[string]string{paramExpect: "3"}},
			wantErr: true,
			want: []contracts.Event{
				statusEvent(`session "w" is still running: its seeding timed out and its rollback failed. Close it by hand with herrscher session close w`),
			},
		},
		{
			name:  "merge success publishes the merged status",
			coord: &recordingCoord{},
			verb:  verbMerge,
			input: contracts.Input{Args: map[string]string{paramWorker: "w"}},
			want:  []contracts.Event{statusEvent("merge handled for lead")},
		},
		{
			name:    "merge failure publishes the refusal",
			coord:   failingCoord{recordingCoord: &recordingCoord{}, err: errors.New("conflict")},
			verb:    verbMerge,
			input:   contracts.Input{Args: map[string]string{paramWorker: "w"}},
			wantErr: true,
			want:    []contracts.Event{statusEvent("merge refused")},
		},
		{
			name:  "done success publishes the delivery status then reported",
			coord: &recordingCoord{},
			verb:  verbDone,
			input: contracts.Input{Args: map[string]string{paramSummary: "fini"}},
			want: []contracts.Event{
				statusEvent("report delivered to lead"),
				coordinationEvent(contracts.CoordinationEvent{Kind: "reported", SourceSession: "lead", ParentSession: "lead", Summary: "fini"}),
			},
		},
		{
			name:    "done failure publishes the refusal and report_failed",
			coord:   failingCoord{recordingCoord: &recordingCoord{}, err: errors.New("no parent")},
			verb:    verbDone,
			input:   contracts.Input{Args: map[string]string{paramSummary: "fini"}},
			wantErr: true,
			want: []contracts.Event{
				statusEvent("report refused"),
				coordinationEvent(contracts.CoordinationEvent{Kind: "report_failed", SourceSession: "lead", Summary: "report refused"}),
			},
		},
		{
			name:  "relay success publishes no status",
			coord: &recordingCoord{},
			verb:  verbRelay,
			input: contracts.Input{Args: map[string]string{paramAgent: "scripter", paramTask: "t"}},
		},
		{
			name:    "relay failure publishes the refusal",
			coord:   failingCoord{recordingCoord: &recordingCoord{}, err: errors.New("no agent")},
			verb:    verbRelay,
			input:   contracts.Input{Args: map[string]string{paramAgent: "scripter", paramTask: "t"}},
			wantErr: true,
			want:    []contracts.Event{statusEvent("handoff refused")},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := newCoordinationHarness(t, tc.coord, nil, fixedLanguageSource(i18n.English))
			_, err := h.reg.Run(h.ctx(t), []string{nsSession, tc.verb}, tc.input)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, want an error: %t", err, tc.wantErr)
			}
			if got, want := eventsJSON(t, h.events.all()), eventsJSON(t, tc.want); got != want {
				t.Fatalf("events = %s, want %s", got, want)
			}
		})
	}
}

func TestSessionCoordinationWarnsTheRefusalInTheLog(t *testing.T) {
	tests := []struct {
		name  string
		coord failingCoord
		verb  string
		input contracts.Input
		want  string
	}{
		{
			name:  "delegate",
			coord: failingCoord{recordingCoord: &recordingCoord{}, err: errors.New("no agent")},
			verb:  verbDelegate,
			input: contracts.Input{Args: map[string]string{paramAgent: "scripter", paramTask: "t"}},
			want:  "session \"lead\": delegate refused: no agent\n",
		},
		{
			name:  "fanout partial failure",
			coord: failingCoord{recordingCoord: &recordingCoord{}, spawned: []string{"scripter-w"}, err: errors.New("boom")},
			verb:  verbFanout,
			input: contracts.Input{Args: map[string]string{paramAgent: "scripter"}, Rest: []string{"t"}},
			want:  "session \"lead\": partial fan-out: 1 launched: boom\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newCoordinationHarness(t, tt.coord, nil, fixedLanguageSource(i18n.English))
			if _, err := h.reg.Run(h.ctx(t), []string{nsSession, tt.verb}, tt.input); err == nil {
				t.Fatal("verb succeeded, want a refusal")
			}
			if got := h.warnings.String(); got != tt.want {
				t.Fatalf("warnings = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestSessionFanoutSpawnsOneWorkerPerPositionalTask(t *testing.T) {
	rc := &recordingCoord{}
	reg, ctx := coordinationRegistry(t, rc)
	_, err := reg.Run(ctx, []string{nsSession, verbFanout}, contracts.Input{Args: map[string]string{paramAgent: "scripter"}, Rest: []string{"module A", "module B"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(rc.fanouts) != 1 || !slices.Equal(rc.fanouts[0].Tasks, []string{"module A", "module B"}) || rc.fanouts[0].FromSession != "lead" {
		t.Fatalf("FanOut requests = %+v, want the two tasks from lead", rc.fanouts)
	}
}

func TestSessionRouteSendsTheCallerAsFromSession(t *testing.T) {
	rc := &recordingCoord{}
	reg, ctx := coordinationRegistry(t, rc)
	_, err := reg.Run(ctx, []string{nsSession, verbRoute}, contracts.Input{Args: map[string]string{paramTask: "lis", paramRole: "research"}})
	if err != nil {
		t.Fatal(err)
	}
	want := contracts.RouteRequest{FromSession: "lead", Task: "lis", Role: "research"}
	if len(rc.routes) != 1 || rc.routes[0] != want {
		t.Fatalf("Route requests = %+v, want [%+v]", rc.routes, want)
	}
}

func TestSessionRelaySendsTheCallerAsFromSession(t *testing.T) {
	rc := &recordingCoord{}
	reg, ctx := coordinationRegistry(t, rc)
	_, err := reg.Run(ctx, []string{nsSession, verbRelay}, contracts.Input{Args: map[string]string{paramAgent: "scripter", paramTask: "lis"}})
	if err != nil {
		t.Fatal(err)
	}
	want := contracts.HandoffRequest{FromSession: "lead", ToAgent: "scripter", Task: "lis"}
	if len(rc.reqs) != 1 || rc.reqs[0] != want {
		t.Fatalf("Handoff requests = %+v, want [%+v]", rc.reqs, want)
	}
}

func TestSessionSealSendsTheCallerAndTheExpectedCount(t *testing.T) {
	rc := &recordingCoord{}
	reg, ctx := coordinationRegistry(t, rc)
	_, err := reg.Run(ctx, []string{nsSession, verbSeal}, contracts.Input{Args: map[string]string{paramExpect: "3"}})
	if err != nil {
		t.Fatal(err)
	}
	want := contracts.SealRequest{FromSession: "lead", Expected: 3}
	if len(rc.seals) != 1 || rc.seals[0] != want {
		t.Fatalf("Seal requests = %+v, want [%+v]", rc.seals, want)
	}
}

func TestSessionMergeSendsTheCallerAndTheWorkerAndReportsTheLead(t *testing.T) {
	rc := &recordingCoord{}
	reg, ctx := coordinationRegistry(t, rc)
	res, err := reg.Run(ctx, []string{nsSession, verbMerge}, contracts.Input{Args: map[string]string{paramWorker: "w"}})
	if err != nil {
		t.Fatal(err)
	}
	want := contracts.MergeRequest{FromSession: "lead", Worker: "w"}
	if len(rc.merges) != 1 || rc.merges[0] != want {
		t.Fatalf("Merge requests = %+v, want [%+v]", rc.merges, want)
	}
	if reply, ok := renderedOK(res, false); !ok || reply != "merge handled for lead" {
		t.Fatalf("reply = %q, want the merged text naming the lead", reply)
	}
}

func TestSessionDoneSendsTheCallerAndTheSummaryAndReportsTheParent(t *testing.T) {
	rc := &recordingCoord{}
	reg, ctx := coordinationRegistry(t, rc)
	res, err := reg.Run(ctx, []string{nsSession, verbDone}, contracts.Input{Args: map[string]string{paramSummary: "fini"}})
	if err != nil {
		t.Fatal(err)
	}
	want := contracts.ReportRequest{FromSession: "lead", Summary: "fini"}
	if len(rc.reports) != 1 || rc.reports[0] != want {
		t.Fatalf("Report requests = %+v, want [%+v]", rc.reports, want)
	}
	if reply, ok := renderedOK(res, false); !ok || reply != "report delivered to lead" {
		t.Fatalf("reply = %q, want the delivery text naming the parent", reply)
	}
}

func TestSessionMergeEndsWhenTheCallerDeadlinePassesWhileWaitingForTheLock(t *testing.T) {
	rc := &recordingCoord{}
	h := newCoordinationHarness(t, rc, nil, fixedLanguageSource(i18n.English))
	h.mergeMu.Lock()
	defer h.mergeMu.Unlock()
	ctx, cancel := context.WithTimeout(h.ctx(t), 20*time.Millisecond)
	defer cancel()
	answered := make(chan error, 1)
	go func() {
		_, err := h.reg.Run(ctx, []string{nsSession, verbMerge}, contracts.Input{Args: map[string]string{paramWorker: "w"}})
		answered <- err
	}()
	select {
	case err := <-answered:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("merge waiting on a held lock answered %v, want the caller's deadline", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("merge kept waiting for the lock past the caller's deadline")
	}
	if len(rc.merges) != 0 {
		t.Fatalf("Merge calls = %d, want none once the lock was never taken", len(rc.merges))
	}
}

func TestSessionMergeVerbsNeverOverlap(t *testing.T) {
	coord := &overlapMergeCoord{recordingCoord: &recordingCoord{}}
	h := newCoordinationHarness(t, coord, nil, fixedLanguageSource(i18n.English))
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			if _, err := h.reg.Run(h.ctx(t), []string{nsSession, verbMerge}, contracts.Input{Args: map[string]string{paramWorker: "w"}}); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if peak := coord.peak.Load(); peak != 1 {
		t.Fatalf("concurrent merges peaked at %d, want 1", peak)
	}
}

func TestSessionSealRefusesACountThatIsNotANumber(t *testing.T) {
	rc := &recordingCoord{}
	reg, ctx := coordinationRegistry(t, rc)
	_, err := reg.Run(ctx, []string{nsSession, verbSeal}, contracts.Input{Args: map[string]string{paramExpect: "trois"}})
	if !errors.Is(err, errCoordinationExpectNumber) {
		t.Fatalf("err = %v, want errCoordinationExpectNumber", err)
	}
	if len(rc.seals) != 0 {
		t.Fatalf("Seal calls = %d, want none", len(rc.seals))
	}
}

func TestSessionCoordinationNeedsACallerSession(t *testing.T) {
	rc := &recordingCoord{}
	h := newCoordinationHarness(t, rc, nil, fixedLanguageSource(i18n.English))
	_, err := h.reg.Run(t.Context(), []string{nsSession, verbDone}, contracts.Input{Args: map[string]string{paramSummary: "fini"}})
	if !errors.Is(err, errCoordinationNoCaller) {
		t.Fatalf("err = %v, want errCoordinationNoCaller", err)
	}
	if len(rc.reports) != 0 {
		t.Fatalf("Report calls = %d, want none", len(rc.reports))
	}
}

func TestSessionCoordinationWithoutAWiredCoordinatorIsRefused(t *testing.T) {
	reg, ctx := coordinationRegistry(t, nil)
	_, err := reg.Run(ctx, []string{nsSession, verbMerge}, contracts.Input{Args: map[string]string{paramWorker: "w"}})
	if !errors.Is(err, errCoordinationNoCoordinator) {
		t.Fatalf("err = %v, want errCoordinationNoCoordinator", err)
	}
}

func TestSessionCoordinationKeepsTheCoordinatorRefusal(t *testing.T) {
	cause := errors.New("worker already merged")
	reg, ctx := coordinationRegistry(t, &refusingMergeCoord{recordingCoord: &recordingCoord{}, err: cause})
	_, err := reg.Run(ctx, []string{nsSession, verbMerge}, contracts.Input{Args: map[string]string{paramWorker: "w"}})
	if !errors.Is(err, cause) {
		t.Fatalf("err = %v, want the coordinator refusal kept in the chain", err)
	}
}

type refusingMergeCoord struct {
	*recordingCoord

	err error
}

func (r *refusingMergeCoord) Merge(context.Context, contracts.MergeRequest) (string, error) {
	return "", r.err
}

func TestSessionCoordinationRefusesAHumanMemberWithoutASession(t *testing.T) {
	rc := &recordingCoord{}
	reg, _ := coordinationRegistry(t, rc)
	ctx := context.WithValue(t.Context(), corePrincipalKey{}, authz.DevicePrincipal("member"))
	_, err := reg.Run(ctx, []string{nsSession, verbMerge}, contracts.Input{Args: map[string]string{paramWorker: "w"}})
	if !errors.Is(err, errCoordinationNoCaller) {
		t.Fatalf("err = %v, want errCoordinationNoCaller", err)
	}
}

type reentrantSealCoord struct {
	*recordingCoord

	h *hub
}

func (r *reentrantSealCoord) Seal(ctx context.Context, req contracts.SealRequest) (string, error) {
	r.h.dispatchMu.Lock()
	defer r.h.dispatchMu.Unlock()
	return r.recordingCoord.Seal(ctx, req)
}

func TestHubDispatchSessionCoordinationAllowsCoordinatorReentry(t *testing.T) {
	h := testHub(t, &hub{classOf: noConnectorVerbs, messages: newHostMessages(), cliMessages: clitext.NewMessages(), warnings: io.Discard, reg: cli.NewRegistry(clitext.NewMessages())})
	if err := mountSessionFamily(h.reg, sessionCoordinationLeaves(testSessionLeafNames(), h.messages, h.cliMessages, nil, fixedLanguageSource(i18n.English), (&coordinationNotices{}).notices(), h.warnings, &coordinatorSlot{coord: &reentrantSealCoord{recordingCoord: &recordingCoord{}, h: h}}, &ctxMutex{})...); err != nil {
		t.Fatal(err)
	}
	ctx := context.WithValue(WithLocalOperator(context.Background()), corePrincipalKey{}, authz.SessionPrincipal("lead"))

	done := make(chan struct{})
	var err error
	go func() {
		_, err = h.Dispatch(ctx, []string{nsSession, verbSeal, "--expected=1"})
		close(done)
	}()

	select {
	case <-done:
		if err != nil {
			t.Fatalf("Dispatch err = %v, want nil", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("session seal held dispatchMu across coordinator re-entry")
	}
}

func eventsJSON(t *testing.T, events []contracts.Event) string {
	t.Helper()
	raw, err := json.Marshal(events)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

type mergeDeadlineCoord struct {
	recordingCoord

	deadline time.Time
	bounded  bool
}

func (c *mergeDeadlineCoord) Merge(ctx context.Context, req contracts.MergeRequest) (string, error) {
	c.deadline, c.bounded = ctx.Deadline()
	return c.recordingCoord.Merge(ctx, req)
}

func TestSessionMergeRunsUnderItsDeclaredBound(t *testing.T) {
	coord := &mergeDeadlineCoord{}
	reg, ctx := coordinationRegistry(t, coord)
	if _, err := reg.Run(ctx, []string{nsSession, verbMerge}, contracts.Input{Args: map[string]string{paramWorker: "w"}}); err != nil {
		t.Fatal(err)
	}
	if !coord.bounded {
		t.Fatal("session merge reached the coordinator without a deadline: its declared bound is not enforced")
	}
	if left := time.Until(coord.deadline); left <= 0 || left > sessionMergeLimit {
		t.Fatalf("session merge deadline is %v away, want within its declared bound %v", left, sessionMergeLimit)
	}
}
