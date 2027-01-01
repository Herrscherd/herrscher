package host

import (
	"context"
	"encoding/json"
	"io"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvalview"
	"github.com/Herrscherd/herrscher/core/internal/commandregistry"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func testApprovals(t *testing.T, change ...func(*approvaldesk.Needs)) *approvaldesk.Desk {
	t.Helper()
	messages := clitext.NewMessages()
	store, err := state.LoadState(filepath.Join(t.TempDir(), "approvals.json"))
	if err != nil {
		t.Fatalf("LoadState: %v", err)
	}
	needs := approvalNeeds(messages, testLanguage(), io.Discard, store, newSessionTable(tableNeeds{messages: messages}), cli.NewRegistry(messages).Index())
	for _, apply := range change {
		apply(&needs)
	}
	return approvaldesk.New(needs)
}

func servedTo(sessions *sessionTable) func(*approvaldesk.Needs) {
	return func(needs *approvaldesk.Needs) { needs.Sessions = approvalSessions{sessions: sessions} }
}

func reportedTo(lang languageSource, warn io.Writer) func(*approvaldesk.Needs) {
	return func(needs *approvaldesk.Needs) {
		needs.Report = approvalTroubleReporter(clitext.NewMessages(), lang, warn)
	}
}

type riskJudge func(context.Context, approval.Request) (approval.Risk, error)

func ratedBy(judge riskJudge) func(*approvaldesk.Needs) {
	return func(needs *approvaldesk.Needs) { needs.Judge = judge }
}

func ruledIn(rules approvaldesk.Rules) func(*approvaldesk.Needs) {
	return func(needs *approvaldesk.Needs) { needs.Rules = rules }
}

func underTree(mounted *cli.Registry) func(*approvaldesk.Needs) {
	return func(needs *approvaldesk.Needs) { needs.Tree = mounted.Index() }
}

func named(ids ...string) func(*approvaldesk.Needs) {
	return func(needs *approvaldesk.Needs) {
		needs.NewID = func() string {
			next := ids[0]
			ids = ids[1:]
			return next
		}
	}
}

func remindedAfter(delay time.Duration) func(*approvaldesk.Needs) {
	return func(needs *approvaldesk.Needs) {
		needs.ReminderAfter = func() time.Duration { return delay }
	}
}

func buildTestRegistry(ctx context.Context, options Options, hostState *state.State, approvals *approvaldesk.Desk, sessions *sessionTable) (*cli.Registry, *hostEngines, error) {
	return servedTestRegistry(ctx, options, hostState, approvals, sessions, serving{})
}

func servedTestHub(ctx context.Context, t *testing.T, options Options, needs hubNeeds) *hub {
	t.Helper()
	giveLocalSources(needs.sessions, options)
	needs.reg = commandregistry.New(clitext.NewMessages())
	engines := newHostEngines(ctx, registryAssembly{
		options:   options,
		store:     needs.store,
		registry:  needs.reg,
		approvals: needs.approvals,
		sessions:  needs.sessions,
		line:      offlineLine{},
		bridges:   idleBridges(options.Runtime),
	})
	served := newHub(needs)
	if err := mountCommandTree(ctx, engines, served.serving(nil, nil, nil)); err != nil {
		t.Fatal(err)
	}
	return served
}

func servedTestRegistry(ctx context.Context, options Options, hostState *state.State, approvals *approvaldesk.Desk, sessions *sessionTable, live serving) (*cli.Registry, *hostEngines, error) {
	giveLocalSources(sessions, options)
	reg := commandregistry.New(clitext.NewMessages())
	engines := newHostEngines(ctx, registryAssembly{
		options:   options,
		store:     hostState,
		registry:  reg,
		approvals: approvals,
		sessions:  sessions,
		line:      offlineLine{},
		bridges:   idleBridges(options.Runtime),
	})
	err := mountCommandTree(ctx, engines, live)
	return reg, engines, err
}

func askDesk(ctx context.Context, approvals *approvaldesk.Desk, session string, req approval.Request, pol approval.Policy, mode approval.Mode, wait time.Duration) (approval.Decision, string) {
	decision, denial := approvals.Decide(ctx, approvaldesk.Question{Session: session, Request: req, Policy: pol, Mode: mode, Wait: wait})
	return decision, approvalview.DenialText(clitext.NewMessages(), testLanguage()(), denial, approvalview.Describe(req))
}

type settledRequest struct {
	decision approval.Decision
	denial   approvaldesk.Denial
}

type waitingRequest struct {
	id        string
	approvals *approvaldesk.Desk
	settled   <-chan settledRequest
}

func askAndWait(t *testing.T, approvals *approvaldesk.Desk, session string, req approval.Request) waitingRequest {
	t.Helper()
	ctx, stop := context.WithCancel(context.Background())
	settled := make(chan settledRequest, 1)
	left := make(chan struct{})
	t.Cleanup(func() {
		stop()
		<-left
	})
	before := waitingIDs(approvals)
	go func() {
		defer close(left)
		decision, denial := approvals.Decide(ctx, approvaldesk.Question{Session: session, Request: req, Policy: askPolicy(), Mode: approval.ModeAsk, Wait: time.Hour})
		settled <- settledRequest{decision: decision, denial: denial}
	}()
	asked := waitingRequest{approvals: approvals, settled: settled}
	awaitSignal(t, pollEvery(t, time.Millisecond), "the request waits for an answer", func() bool {
		for _, id := range waitingIDs(approvals) {
			if !slices.Contains(before, id) {
				asked.id = id
				return true
			}
		}
		return false
	})
	return asked
}

func askAndSettle(t *testing.T, approvals *approvaldesk.Desk, req approval.Request, scope approvaldesk.Scope) {
	t.Helper()
	asked := askAndWait(t, approvals, "s1", req)
	if !approvals.Settle(asked.id, approvaldesk.Answer{Scope: scope}) {
		t.Fatal("the answer was not taken")
	}
	<-asked.settled
}

func allowAlways(t *testing.T, approvals *approvaldesk.Desk, req approval.Request) {
	t.Helper()
	askAndSettle(t, approvals, req, approvaldesk.Always)
}

func waitingIDs(approvals *approvaldesk.Desk) []string {
	waiting := approvals.Waiting()
	ids := make([]string, 0, len(waiting))
	for idx := range waiting {
		ids = append(ids, waiting[idx].ID)
	}
	return ids
}

func assertSettlement(t *testing.T, asked waitingRequest, answered bool) {
	t.Helper()
	if _, waits := asked.approvals.Find(asked.id); waits == answered {
		t.Fatalf("the request still waits: %v, want settled: %v", waits, answered)
	}
}

type listedApprovalRow struct {
	ID       string        `json:"id"`
	Session  string        `json:"session"`
	Tool     string        `json:"tool"`
	Subject  string        `json:"subject"`
	Age      time.Duration `json:"age"`
	Deadline time.Time     `json:"deadline"`
	Risk     *string       `json:"risk"`
}

func approveOver(t *testing.T, store *state.State, approvals *approvaldesk.Desk, sessions *sessionTable, access *connection.Access) *cli.Registry {
	t.Helper()
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := mountApproveFamily(reg, clitext.NewMessages(), testLanguage(), store, approvals, consentOver(store, approvals), sessions, access, nil); err != nil {
		t.Fatalf("mountApproveFamily: %v", err)
	}
	return reg
}

func pendingList(t *testing.T, approvals *approvaldesk.Desk, sessions *sessionTable) *cli.Registry {
	t.Helper()
	store := authzState(t, nil, nil)
	return approveOver(t, store, approvals, sessions, accessOver(t, store, sessions))
}

func listedApprovals(ctx context.Context, t *testing.T, reg *cli.Registry) []listedApprovalRow {
	t.Helper()
	listed, err := dispatchText(ctx, reg, []string{"approve", "list", "--json"})
	if err != nil {
		t.Fatalf("approve list: %v", err)
	}
	var rows []listedApprovalRow
	if err := json.Unmarshal([]byte(listed), &rows); err != nil {
		t.Fatalf("approve list %q does not decode: %v", listed, err)
	}
	return rows
}

func listedSessions(ctx context.Context, t *testing.T, reg *cli.Registry) []string {
	t.Helper()
	rows := listedApprovals(ctx, t, reg)
	sessions := make([]string, 0, len(rows))
	for idx := range rows {
		sessions = append(sessions, rows[idx].Session)
	}
	return sessions
}
