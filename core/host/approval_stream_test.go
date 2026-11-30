//go:build !windows

package host

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/approval"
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

func newApprovalStreamDriver(publish func(string, contracts.Event), gateways ...contracts.GatewaySet) *sessionDriver {
	return &sessionDriver{messages: newHostMessages(), cliMessages: clitext.NewMessages(), persists: newPersistWrites(), name: "s1", operator: fixedLanguageSource(i18n.English), gateways: gateways, emitTap: eventTap(publish, "s1")}
}

func TestApprovalReachesEventSubscribersWithItsSession(t *testing.T) {
	es := newEventSocket()
	defer es.closeAll()
	server, client := net.Pipe()
	defer closeRead(client)
	es.add(server)

	sessions := newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil)
	sessions.register("s1", newApprovalStreamDriver(es.Publish))
	approvals := newApprovalTable(io.Discard)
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

	if !answerApprovalPick(approvals, "s1", approvalPickPrefix+pending.ID+":allow") {
		t.Fatal("the allow button must settle the pending call")
	}
	awaitAsk(t, out)
	answer := readStreamedEvents(t, client, 1)[0]
	if answer.T != eventwire.EventApprovalAnswer || answer.Value != pending.ID || answer.Text != approval.Allow.String() || answer.Session != "s1" {
		t.Fatalf("answer event = %+v, want allow on s1", answer)
	}
}

func TestAnUnansweredApprovalIsPublishedAsExpired(t *testing.T) {
	es := newEventSocket()
	defer es.closeAll()
	server, client := net.Pipe()
	defer closeRead(client)
	es.add(server)

	sessions := newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil)
	sessions.register("s1", newApprovalStreamDriver(es.Publish))
	approvals := newApprovalTable(io.Discard)
	approvals.warn = &bytes.Buffer{}
	out := askInBackground(approvals, sessions, "s1", approval.Request{Tool: "Bash", Subject: "make test"}, askPolicy(), approval.ModeAsk, 50*time.Millisecond)
	pending := onlyPending(t, approvals)
	awaitAsk(t, out)

	events := readStreamedEvents(t, client, 3)
	answer := events[len(events)-1]
	if answer.T != eventwire.EventApprovalAnswer || answer.Value != pending.ID || answer.Text != approvalExpired {
		t.Fatalf("last event = %+v, want the expiry of %s", answer, pending.ID)
	}
}

func TestEnvValueStaysOffTheEventStreamButNotTheChat(t *testing.T) {
	gw := &eventGateway{menuGatewayFake: &menuGatewayFake{}}
	var tapped []contracts.Event
	driver := &sessionDriver{messages: newHostMessages(), cliMessages: clitext.NewMessages(), persists: newPersistWrites(), name: "s1", operator: fixedLanguageSource(i18n.English), gateways: []contracts.GatewaySet{{Gateway: gw, Reader: gw}}, emitTap: func(e contracts.Event) { tapped = append(tapped, e) }}
	driver.askApproval(context.Background(), "id1", approval.Request{Tool: approval.VerbTool, Subject: "env set API_HOST hunter2"}, time.Now().Add(time.Minute))

	if !hasSubjectEvent(gw.emitted, "id1", "Herrscher(env set API_HOST hunter2)") {
		t.Fatalf("the chat gateway must keep the full subject: %+v", gw.emitted)
	}
	for _, event := range tapped {
		if strings.Contains(event.Text, "hunter2") {
			t.Fatalf("the event stream carries the env value: %+v", event)
		}
	}
	if !hasSubjectEvent(tapped, "id1", "Herrscher(env set API_HOST …)") {
		t.Fatalf("the event stream subject = %+v, want the key without its value", tapped)
	}
}

func TestStreamSubjectHidesValuesOnlyOfValueVerbs(t *testing.T) {
	tests := []struct {
		name string
		req  approval.Request
		want string
	}{
		{name: "env set hides the value", req: approval.Request{Tool: approval.VerbTool, Subject: "env set API_HOST hunter2"}, want: "Herrscher(env set API_HOST …)"},
		{name: "config set hides the value", req: approval.Request{Tool: approval.VerbTool, Subject: "config set mail.password s3cret"}, want: "Herrscher(config set mail.password …)"},
		{name: "env unset keeps the key", req: approval.Request{Tool: approval.VerbTool, Subject: "env unset API_HOST"}, want: "Herrscher(env unset API_HOST …)"},
		{name: "other verbs are shown whole", req: approval.Request{Tool: approval.VerbTool, Subject: "drive write notes/a.md"}, want: "Herrscher(drive write notes/a.md)"},
		{name: "tools are shown whole", req: approval.Request{Tool: "Bash", Subject: "env set X y"}, want: "Bash(env set X y)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := streamSubject(tt.req); got != tt.want {
				t.Fatalf("streamSubject = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestResumedStreamShowsAnAnsweredApprovalAsAnswered(t *testing.T) {
	journal := newEventJournal()
	es := newJournaledEventSocket(journal)
	sessions := newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil)
	sessions.register("s1", newApprovalStreamDriver(es.Publish))
	approvals := newApprovalTable(io.Discard)
	approvals.warn = &bytes.Buffer{}
	out := askInBackground(approvals, sessions, "s1", approval.Request{Tool: "Bash", Subject: "make test"}, askPolicy(), approval.ModeAsk, time.Minute)
	pending := onlyPending(t, approvals)
	answerApprovalPick(approvals, "s1", approvalPickPrefix+pending.ID+":deny")
	awaitAsk(t, out)

	replay := journal.catchUp(EventCursor{Session: "s1"}, journal.current())
	var last wireEvent
	for _, event := range replay {
		if event.Value == pending.ID {
			last = event
		}
	}
	if last.T != eventwire.EventApprovalAnswer || last.Text != approval.Deny.String() {
		t.Fatalf("a late subscriber must see the approval closed last, got %+v", last)
	}
}
