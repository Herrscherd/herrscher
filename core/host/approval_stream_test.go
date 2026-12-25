//go:build !windows

package host

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net"
	"slices"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/protocol"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvalview"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/eventjournal"
	"github.com/Herrscherd/herrscher/core/internal/eventsocket"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type streamedEvent struct {
	Session string `json:"session"`
	T       string `json:"t"`
	Value   string `json:"value"`
	Text    string `json:"text"`
}

func readStreamedEvents(t *testing.T, conn net.Conn, want int) []streamedEvent {
	t.Helper()
	if err := conn.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	reader := bufio.NewReader(conn)
	var got []streamedEvent
	for len(got) < want {
		line, err := reader.ReadBytes('\n')
		if err != nil {
			t.Fatalf("read after %d events: %v", len(got), err)
		}
		var event streamedEvent
		if err := json.Unmarshal(line, &event); err != nil {
			t.Fatalf("unmarshal %q: %v", line, err)
		}
		if strings.HasPrefix(event.T, "approval") {
			got = append(got, event)
		}
	}
	return got
}

func newApprovalStreamDriver(publish func(string, contracts.Event)) *sessionDriver {
	return delivering(&sessionDriver{audience: followedBy(), messages: clitext.NewMessages(), persists: newPersistWrites(), name: "s1", operator: fixedLanguageSource(i18n.English), emitTap: eventTap(publish, "s1")})
}

func TestApprovalReachesEventSubscribersWithItsSession(t *testing.T) {
	es := testEventSocket()
	defer es.Close()
	server, client := net.Pipe()
	defer obs.CloseRead(client)
	es.Attach(server, func() {})

	sessions := newSessionTable(clitext.NewMessages(), nil, nil)
	sessions.register("s1", newApprovalStreamDriver(es.Publish))
	approvals := testApprovals(t, servedTo(sessions))
	out := askInBackground(approvals, "s1", approval.Request{Tool: "Bash", Subject: "make test"}, askPolicy(), approval.ModeAsk, time.Minute)
	pending := onlyPending(t, approvals)

	got := readStreamedEvents(t, client, 2)
	if got[0].T != eventwire.EventApproval || got[0].Value != pending.ID || got[0].Session != "s1" {
		t.Fatalf("first approval event = %+v, want approval %s on s1", got[0], pending.ID)
	}
	if got[1].T != eventwire.EventApprovalSubject || got[1].Value != pending.ID || got[1].Text != "Bash(make test)" {
		t.Fatalf("second approval event = %+v, want the subject", got[1])
	}

	if handled, err := approvalview.AnswerPick(clitext.NewMessages(), approvals, "s1", approvalview.Pick(pending.ID, approvaldesk.Once)); err != nil || !handled {
		t.Fatal("the allow button must settle the pending call")
	}
	awaitAsk(t, out)
	answer := readStreamedEvents(t, client, 1)[0]
	if answer.T != eventwire.EventApprovalAnswered || answer.Value != pending.ID || answer.Text != approval.Allow.String() || answer.Session != "s1" {
		t.Fatalf("answer event = %+v, want allow on s1", answer)
	}
}

func TestAnUnansweredApprovalIsPublishedAsExpired(t *testing.T) {
	es := testEventSocket()
	defer es.Close()
	server, client := net.Pipe()
	defer obs.CloseRead(client)
	es.Attach(server, func() {})

	sessions := newSessionTable(clitext.NewMessages(), nil, nil)
	sessions.register("s1", newApprovalStreamDriver(es.Publish))
	approvals := testApprovals(t, servedTo(sessions))
	out := askInBackground(approvals, "s1", approval.Request{Tool: "Bash", Subject: "make test"}, askPolicy(), approval.ModeAsk, 50*time.Millisecond)
	pending := onlyPending(t, approvals)
	awaitAsk(t, out)

	events := readStreamedEvents(t, client, 3)
	answer := events[len(events)-1]
	if answer.T != eventwire.EventApprovalAnswered || answer.Value != pending.ID || answer.Text != protocol.ApprovalOutcomeExpired {
		t.Fatalf("last event = %+v, want the expiry of %s", answer, pending.ID)
	}
}

func TestEnvValueStaysOffTheEventStreamButNotTheChat(t *testing.T) {
	gw := &eventGateway{menuGatewayFake: &menuGatewayFake{}}
	var tapped []contracts.Event
	driver := delivering(&sessionDriver{messages: clitext.NewMessages(), persists: newPersistWrites(), name: "s1", operator: fixedLanguageSource(i18n.English), audience: followedBy(contracts.GatewaySet{Gateway: gw, Reader: gw}), emitTap: func(e contracts.Event) { tapped = append(tapped, e) }})
	req := approval.Request{Tool: approval.VerbTool, Subject: "env set --key API_HOST --value hunter2", Shown: "env set --key API_HOST --value …"}
	driver.prompter().AskApproval(context.Background(), approvalview.Asked{ID: "id1", Request: req, Deadline: time.Now().Add(time.Minute)})

	if !hasSubjectEvent(gw.emitted, "id1", "Herrscher(env set --key API_HOST --value hunter2)") {
		t.Fatalf("the chat gateway must keep the full subject: %+v", gw.emitted)
	}
	for _, event := range tapped {
		if strings.Contains(event.Text, "hunter2") {
			t.Fatalf("the event stream carries the env value: %+v", event)
		}
	}
	if !hasSubjectEvent(tapped, "id1", "Herrscher(env set --key API_HOST --value …)") {
		t.Fatalf("the event stream subject = %+v, want the displayed subject", tapped)
	}
}

func TestApprovalEndedWithItsSessionStillReachesTheStream(t *testing.T) {
	es := testEventSocket()
	defer es.Close()
	server, client := net.Pipe()
	defer obs.CloseRead(client)
	es.Attach(server, func() {})

	sessions := newSessionTable(clitext.NewMessages(), nil, nil)
	driver := newApprovalStreamDriver(es.Publish)
	sessions.register("s1", driver)
	approvals := testApprovals(t, servedTo(sessions))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	out := make(chan askResult, 1)
	go func() {
		decision, reason := askDesk(ctx, approvals, "s1", approval.Request{Tool: "Bash", Subject: "make test"}, askPolicy(), approval.ModeAsk, time.Minute)
		out <- askResult{decision: decision, reason: reason}
	}()
	pending := onlyPending(t, approvals)
	readStreamedEvents(t, client, 2)
	sessions.unregister("s1", driver)
	cancel()
	awaitAsk(t, out)

	answer := readStreamedEvents(t, client, 1)[0]
	if answer.T != eventwire.EventApprovalAnswered || answer.Value != pending.ID || answer.Text != protocol.ApprovalOutcomeEnded {
		t.Fatalf("answer event = %+v, want the session end of %s", answer, pending.ID)
	}
	if left := approvals.Waiting(); len(left) != 0 {
		t.Fatalf("a closed approval is still pending: %+v", left)
	}
}

func TestApprovalListHidesSecretValues(t *testing.T) {
	sessions := newSessionTable(clitext.NewMessages(), nil, nil)
	sessions.register("s1", newApprovalStreamDriver(func(string, contracts.Event) {}))
	approvals := testApprovals(t, servedTo(sessions))
	req := approval.Request{Tool: approval.VerbTool, Subject: "config set --key mail.password --value hunter2", Shown: "config set --key mail.password --value …"}
	out := askInBackground(approvals, "s1", req, askPolicy(), approval.ModeAsk, time.Minute)
	pending := onlyPending(t, approvals)

	listed, err := dispatchText(WithLocalOperator(t.Context()), pendingList(t, approvals, sessions), []string{"approve", "list", "--json"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(listed, "hunter2") || !strings.Contains(listed, "mail.password") {
		t.Fatalf("approve list = %s, want the key without its value", listed)
	}
	mustAnswerApprovalPick(t, approvals, "s1", approvalview.Pick(pending.ID, approvaldesk.Refused))
	awaitAsk(t, out)
}

func TestApprovalLineageFollowsDelegationAndStopsOnACycle(t *testing.T) {
	st := authzState(t, []state.Session{
		{Name: "lead"},
		{Name: "worker", Parent: "lead"},
		{Name: "grandchild", Parent: "worker"},
		{Name: "stranger"},
		{Name: "a", Parent: "b"},
		{Name: "b", Parent: "a"},
	}, nil)
	if got := lineageOf(st, "grandchild"); !slices.Equal(got, []string{"grandchild", "worker", "lead"}) {
		t.Fatalf("lineage of grandchild = %v, want its delegation chain", got)
	}
	if got := lineageOf(st, "stranger"); !slices.Equal(got, []string{"stranger"}) {
		t.Fatalf("lineage of stranger = %v, want itself alone", got)
	}
	if got := lineageOf(st, "a"); !slices.Equal(got, []string{"a", "b"}) {
		t.Fatalf("lineage across a cycle = %v, want the walk stopped at its loop", got)
	}
}

func TestResumedStreamShowsAnAnsweredApprovalAsAnswered(t *testing.T) {
	journal := eventjournal.New(time.Now())
	es := eventsocket.New(journal, time.Now)
	sessions := newSessionTable(clitext.NewMessages(), nil, nil)
	sessions.register("s1", newApprovalStreamDriver(es.Publish))
	approvals := testApprovals(t, servedTo(sessions))
	out := askInBackground(approvals, "s1", approval.Request{Tool: "Bash", Subject: "make test"}, askPolicy(), approval.ModeAsk, time.Minute)
	pending := onlyPending(t, approvals)
	mustAnswerApprovalPick(t, approvals, "s1", approvalview.Pick(pending.ID, approvaldesk.Refused))
	awaitAsk(t, out)

	replay := journal.CatchUp(protocol.EventCursor{Session: "s1"}, journal.Current())
	var last protocol.EventFrame
	for _, event := range replay {
		if event.Value == pending.ID {
			last = event
		}
	}
	if last.T != eventwire.EventApprovalAnswered || last.Text != approval.Deny.String() {
		t.Fatalf("a late subscriber must see the approval closed last, got %+v", last)
	}
}

func TestAOneShotSeedsApprovalReachesTheStreamUnderItsSession(t *testing.T) {
	es := testEventSocket()
	defer es.Close()
	server, client := net.Pipe()
	defer obs.CloseRead(client)
	es.Attach(server, func() {})

	sessions := newSessionTable(clitext.NewMessages(), nil, nil)
	driver := delivering(&sessionDriver{audience: followedBy(), messages: clitext.NewMessages(), persists: newPersistWrites(), name: "seed", operator: fixedLanguageSource(i18n.English), emitTap: eventTap(es.Publish, "seed")})
	sessions.observe("seed", driver)
	approvals := testApprovals(t, servedTo(sessions))
	out := askInBackground(approvals, "seed", approval.Request{Tool: "Bash", Subject: "make test"}, askPolicy(), approval.ModeAsk, time.Minute)
	pending := onlyPending(t, approvals)

	opened := readStreamedEvents(t, client, 2)
	if opened[0].T != eventwire.EventApproval || opened[0].Value != pending.ID || opened[0].Session != "seed" {
		t.Fatalf("one-shot approval event = %+v, want approval %s on seed", opened[0], pending.ID)
	}
	if handled, err := approvalview.AnswerPick(clitext.NewMessages(), approvals, "seed", approvalview.Pick(pending.ID, approvaldesk.Refused)); err != nil || !handled {
		t.Fatal("the deny button must settle the pending call")
	}
	awaitAsk(t, out)
	answer := readStreamedEvents(t, client, 1)[0]
	if answer.T != eventwire.EventApprovalAnswered || answer.Value != pending.ID || answer.Text != approval.Deny.String() || answer.Session != "seed" {
		t.Fatalf("answer event = %+v, want deny on seed", answer)
	}
}

func TestAnApprovalAnsweredAfterTheSeedGateShutsStillReachesTheStream(t *testing.T) {
	es := testEventSocket()
	defer es.Close()
	server, client := net.Pipe()
	defer obs.CloseRead(client)
	es.Attach(server, func() {})

	runtime := oneShotSeedRuntime{messages: clitext.NewMessages(), warnings: io.Discard, publish: es.Publish}
	driver := delivering(&sessionDriver{audience: followedBy(), messages: clitext.NewMessages(), persists: newPersistWrites(), name: "seed", operator: fixedLanguageSource(i18n.English)})
	gate := attachOneShotTaps(driver, state.Session{Person: authz.LocalPersonID, Name: "seed"}, runtime)
	sessions := newSessionTable(clitext.NewMessages(), nil, nil)
	sessions.observe("seed", driver)
	approvals := testApprovals(t, servedTo(sessions))
	out := askInBackground(approvals, "seed", approval.Request{Tool: "Bash", Subject: "make test"}, askPolicy(), approval.ModeAsk, time.Minute)
	pending := onlyPending(t, approvals)
	readStreamedEvents(t, client, 2)

	gate.shut()
	if handled, err := approvalview.AnswerPick(clitext.NewMessages(), approvals, "seed", approvalview.Pick(pending.ID, approvaldesk.Refused)); err != nil || !handled {
		t.Fatal("the deny button must settle the pending call")
	}
	awaitAsk(t, out)
	answer := readStreamedEvents(t, client, 1)[0]
	if answer.T != eventwire.EventApprovalAnswered || answer.Value != pending.ID || answer.Text != approval.Deny.String() {
		t.Fatalf("answer event = %+v, want the closed approval %s to reach the stream", answer, pending.ID)
	}
}
