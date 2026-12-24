//go:build !windows

package host

import (
	"bufio"
	"bytes"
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
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/approval"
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
	return &sessionDriver{messages: clitext.NewMessages(), cliMessages: clitext.NewMessages(), persists: newPersistWrites(), name: "s1", operator: fixedLanguageSource(i18n.English), emitTap: eventTap(publish, "s1")}
}

func TestApprovalReachesEventSubscribersWithItsSession(t *testing.T) {
	es := newEventSocket()
	defer es.closeAll()
	server, client := net.Pipe()
	defer obs.CloseRead(client)
	es.add(server)

	sessions := newSessionTable(clitext.NewMessages(), clitext.NewMessages(), nil, nil)
	sessions.register("s1", newApprovalStreamDriver(es.Publish))
	approvals := newApprovalTableWithNoMountedLeaf(io.Discard)
	approvals.warn = &bytes.Buffer{}
	out := askInBackground(approvals, sessions, "s1", approval.Request{Tool: "Bash", Subject: "make test"}, askPolicy(), approval.ModeAsk, time.Minute)
	pending := onlyPending(t, approvals)

	got := readStreamedEvents(t, client, 2)
	if got[0].T != eventwire.EventApproval || got[0].Value != pending.ID || got[0].Session != "s1" {
		t.Fatalf("first approval event = %+v, want approval %s on s1", got[0], pending.ID)
	}
	if got[1].T != eventwire.EventApprovalSubject || got[1].Value != pending.ID || got[1].Text != "Bash(make test)" {
		t.Fatalf("second approval event = %+v, want the subject", got[1])
	}

	if handled, err := answerApprovalPick(approvals, "s1", approvalPickPrefix+pending.ID+":allow"); err != nil || !handled {
		t.Fatal("the allow button must settle the pending call")
	}
	awaitAsk(t, out)
	answer := readStreamedEvents(t, client, 1)[0]
	if answer.T != eventwire.EventApprovalAnswered || answer.Value != pending.ID || answer.Text != approval.Allow.String() || answer.Session != "s1" {
		t.Fatalf("answer event = %+v, want allow on s1", answer)
	}
}

func TestAnUnansweredApprovalIsPublishedAsExpired(t *testing.T) {
	es := newEventSocket()
	defer es.closeAll()
	server, client := net.Pipe()
	defer obs.CloseRead(client)
	es.add(server)

	sessions := newSessionTable(clitext.NewMessages(), clitext.NewMessages(), nil, nil)
	sessions.register("s1", newApprovalStreamDriver(es.Publish))
	approvals := newApprovalTableWithNoMountedLeaf(io.Discard)
	approvals.warn = &bytes.Buffer{}
	out := askInBackground(approvals, sessions, "s1", approval.Request{Tool: "Bash", Subject: "make test"}, askPolicy(), approval.ModeAsk, 50*time.Millisecond)
	pending := onlyPending(t, approvals)
	awaitAsk(t, out)

	events := readStreamedEvents(t, client, 3)
	answer := events[len(events)-1]
	if answer.T != eventwire.EventApprovalAnswered || answer.Value != pending.ID || answer.Text != approvalExpired {
		t.Fatalf("last event = %+v, want the expiry of %s", answer, pending.ID)
	}
}

func TestEnvValueStaysOffTheEventStreamButNotTheChat(t *testing.T) {
	gw := &eventGateway{menuGatewayFake: &menuGatewayFake{}}
	var tapped []contracts.Event
	driver := &sessionDriver{messages: clitext.NewMessages(), cliMessages: clitext.NewMessages(), persists: newPersistWrites(), name: "s1", operator: fixedLanguageSource(i18n.English), gateways: []contracts.GatewaySet{{Gateway: gw, Reader: gw}}, emitTap: func(e contracts.Event) { tapped = append(tapped, e) }}
	req := approval.Request{Tool: approval.VerbTool, Subject: "env set --key API_HOST --value hunter2", Shown: "env set --key API_HOST --value …"}
	driver.askApproval(context.Background(), "id1", req, time.Now().Add(time.Minute))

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

func TestStreamSubjectShowsOnlyTheDisplayedSubject(t *testing.T) {
	tests := []struct {
		name string
		req  approval.Request
		want string
	}{
		{name: "a verb shows its displayed form", req: approval.Request{Tool: approval.VerbTool, Subject: "drive write notes/a.md", Shown: "drive write notes/a.md"}, want: "Herrscher(drive write notes/a.md)"},
		{name: "a verb without a displayed form is hidden", req: approval.Request{Tool: approval.VerbTool, Subject: "env set API_HOST hunter2"}, want: "Herrscher(…)"},
		{name: "a tool shows its subject", req: approval.Request{Tool: "Bash", Subject: "make test"}, want: "Bash(make test)"},
		{name: "a tool without subject shows its name", req: approval.Request{Tool: "Bash"}, want: "Bash"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := streamSubject(tt.req); got != tt.want {
				t.Fatalf("streamSubject = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestStreamSubjectIsBoundedWhateverTheTool(t *testing.T) {
	long := strings.Repeat("x", 3*subjectMaxLen)
	for _, req := range []approval.Request{
		{Tool: "Bash", Subject: long},
		{Tool: approval.VerbTool, Subject: long, Shown: long},
	} {
		if got := []rune(streamSubject(req)); len(got) > subjectMaxLen+1 {
			t.Fatalf("streamSubject(%s) has %d runes, want at most %d", req.Tool, len(got), subjectMaxLen+1)
		}
	}
}

func TestApprovalEndedWithItsSessionStillReachesTheStream(t *testing.T) {
	es := newEventSocket()
	defer es.closeAll()
	server, client := net.Pipe()
	defer obs.CloseRead(client)
	es.add(server)

	sessions := newSessionTable(clitext.NewMessages(), clitext.NewMessages(), nil, nil)
	driver := newApprovalStreamDriver(es.Publish)
	sessions.register("s1", driver)
	approvals := newApprovalTableWithNoMountedLeaf(io.Discard)
	approvals.warn = &bytes.Buffer{}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	out := make(chan askResult, 1)
	go func() {
		decision, reason := askApproval(ctx, approvals, sessions, "s1", approval.Request{Tool: "Bash", Subject: "make test"}, askPolicy(), approval.ModeAsk, time.Minute, 0)
		out <- askResult{decision: decision, reason: reason}
	}()
	pending := onlyPending(t, approvals)
	readStreamedEvents(t, client, 2)
	sessions.unregister("s1", driver)
	cancel()
	awaitAsk(t, out)

	answer := readStreamedEvents(t, client, 1)[0]
	if answer.T != eventwire.EventApprovalAnswered || answer.Value != pending.ID || answer.Text != approvalEnded {
		t.Fatalf("answer event = %+v, want the session end of %s", answer, pending.ID)
	}
	if left := pendingApprovals(approvals, nil); len(left) != 0 {
		t.Fatalf("a closed approval is still pending: %+v", left)
	}
}

func TestApprovalListHidesSecretValues(t *testing.T) {
	sessions := newSessionTable(clitext.NewMessages(), clitext.NewMessages(), nil, nil)
	sessions.register("s1", newApprovalStreamDriver(func(string, contracts.Event) {}))
	approvals := newApprovalTableWithNoMountedLeaf(io.Discard)
	approvals.warn = &bytes.Buffer{}
	req := approval.Request{Tool: approval.VerbTool, Subject: "config set --key mail.password --value hunter2", Shown: "config set --key mail.password --value …"}
	out := askInBackground(approvals, sessions, "s1", req, askPolicy(), approval.ModeAsk, time.Minute)
	pending := onlyPending(t, approvals)

	listed, err := renderApprovalListing(i18n.English, pendingApprovals(approvals, nil), true)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(listed, "hunter2") || !strings.Contains(listed, "mail.password") {
		t.Fatalf("approve list = %s, want the key without its value", listed)
	}
	mustAnswerApprovalPick(t, approvals, "s1", approvalPickPrefix+pending.ID+":deny")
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
	journal := newEventJournal()
	es := newJournaledEventSocket(journal)
	sessions := newSessionTable(clitext.NewMessages(), clitext.NewMessages(), nil, nil)
	sessions.register("s1", newApprovalStreamDriver(es.Publish))
	approvals := newApprovalTableWithNoMountedLeaf(io.Discard)
	approvals.warn = &bytes.Buffer{}
	out := askInBackground(approvals, sessions, "s1", approval.Request{Tool: "Bash", Subject: "make test"}, askPolicy(), approval.ModeAsk, time.Minute)
	pending := onlyPending(t, approvals)
	mustAnswerApprovalPick(t, approvals, "s1", approvalPickPrefix+pending.ID+":deny")
	awaitAsk(t, out)

	replay := journal.catchUp(EventCursor{Session: "s1"}, journal.current())
	var last wireEvent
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
	es := newEventSocket()
	defer es.closeAll()
	server, client := net.Pipe()
	defer obs.CloseRead(client)
	es.add(server)

	sessions := newSessionTable(clitext.NewMessages(), clitext.NewMessages(), nil, nil)
	driver := &sessionDriver{messages: clitext.NewMessages(), cliMessages: clitext.NewMessages(), persists: newPersistWrites(), name: "seed", operator: fixedLanguageSource(i18n.English), emitTap: eventTap(es.Publish, "seed")}
	sessions.observe("seed", driver)
	approvals := newApprovalTableWithNoMountedLeaf(io.Discard)
	approvals.warn = &bytes.Buffer{}
	out := askInBackground(approvals, sessions, "seed", approval.Request{Tool: "Bash", Subject: "make test"}, askPolicy(), approval.ModeAsk, time.Minute)
	pending := onlyPending(t, approvals)

	opened := readStreamedEvents(t, client, 2)
	if opened[0].T != eventwire.EventApproval || opened[0].Value != pending.ID || opened[0].Session != "seed" {
		t.Fatalf("one-shot approval event = %+v, want approval %s on seed", opened[0], pending.ID)
	}
	if handled, err := answerApprovalPick(approvals, "seed", approvalPickPrefix+pending.ID+":deny"); err != nil || !handled {
		t.Fatal("the deny button must settle the pending call")
	}
	awaitAsk(t, out)
	answer := readStreamedEvents(t, client, 1)[0]
	if answer.T != eventwire.EventApprovalAnswered || answer.Value != pending.ID || answer.Text != approval.Deny.String() || answer.Session != "seed" {
		t.Fatalf("answer event = %+v, want deny on seed", answer)
	}
}

func TestAnApprovalAnsweredAfterTheSeedGateShutsStillReachesTheStream(t *testing.T) {
	es := newEventSocket()
	defer es.closeAll()
	server, client := net.Pipe()
	defer obs.CloseRead(client)
	es.add(server)

	runtime := oneShotSeedRuntime{messages: clitext.NewMessages(), warnings: io.Discard, publish: es.Publish}
	driver := &sessionDriver{messages: clitext.NewMessages(), cliMessages: clitext.NewMessages(), persists: newPersistWrites(), name: "seed", operator: fixedLanguageSource(i18n.English)}
	gate := attachOneShotTaps(driver, state.Session{Person: state.LocalPersonID, Name: "seed"}, runtime)
	sessions := newSessionTable(clitext.NewMessages(), clitext.NewMessages(), nil, nil)
	sessions.observe("seed", driver)
	approvals := newApprovalTableWithNoMountedLeaf(io.Discard)
	approvals.warn = &bytes.Buffer{}
	out := askInBackground(approvals, sessions, "seed", approval.Request{Tool: "Bash", Subject: "make test"}, askPolicy(), approval.ModeAsk, time.Minute)
	pending := onlyPending(t, approvals)
	readStreamedEvents(t, client, 2)

	gate.shut()
	if handled, err := answerApprovalPick(approvals, "seed", approvalPickPrefix+pending.ID+":deny"); err != nil || !handled {
		t.Fatal("the deny button must settle the pending call")
	}
	awaitAsk(t, out)
	answer := readStreamedEvents(t, client, 1)[0]
	if answer.T != eventwire.EventApprovalAnswered || answer.Value != pending.ID || answer.Text != approval.Deny.String() {
		t.Fatalf("answer event = %+v, want the closed approval %s to reach the stream", answer, pending.ID)
	}
}
