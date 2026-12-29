package bridgelink

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/echotest"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/protocol"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/control"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/runtimetest"
)

const rawAnswerWait = 5 * time.Second

func served(t *testing.T, ask contracts.ApprovalAsker) (*Server, func() *control.Conn) {
	t.Helper()
	path := runtimetest.SocketPath(t, "bridge.sock")
	server := serveAt(t, path, ask)
	return server, func() *control.Conn {
		conn, dialErr := control.DialContext(t.Context(), path)
		if dialErr != nil {
			t.Fatalf("dial: %v", dialErr)
		}
		t.Cleanup(func() { obs.CloseRead(conn) })
		return conn
	}
}

func serveAt(t *testing.T, path string, ask contracts.ApprovalAsker) *Server {
	t.Helper()
	listener, err := control.Listen(t.Context(), path)
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	acceptor := control.Serve(t.Context(), listener)
	t.Cleanup(func() { obs.CloseRead(acceptor) })
	server := NewServer(Approvals{Ask: ask, Messages: clitext.NewMessages(), Language: func() i18n.Language { return i18n.English }})
	go server.Serve(t.Context(), acceptor.Conns())
	return server
}

func heard(conn *control.Conn) <-chan contracts.Event {
	events := make(chan contracts.Event, 4)
	go func() {
		defer close(events)
		obs.LogCleanup(conn.Scan(func(event contracts.Event) error {
			events <- event
			return nil
		}))
	}()
	return events
}

func awaitEvent(t *testing.T, events <-chan contracts.Event) contracts.Event {
	t.Helper()
	select {
	case event := <-events:
		return event
	case <-time.After(5 * time.Second):
		t.Fatal("nothing came through the bridge")
	}
	return contracts.Event{}
}

func bridgeAnswer(t *testing.T, ask contracts.ApprovalAsker, request contracts.ApprovalRequest) contracts.ApprovalAnswer {
	t.Helper()
	_, dial := served(t, ask)
	conn := dial()
	events := heard(conn)
	if err := conn.Write(contracts.Event{Body: contracts.ApprovalAskEvent{Request: request}}); err != nil {
		t.Fatalf("write request: %v", err)
	}
	event := awaitEvent(t, events)
	answered, ok := event.Body.(contracts.ApprovalAnswerEvent)
	if !ok {
		t.Fatalf("event %q, want an approval answer", eventview.Of(event).Type)
	}
	answer := answered.Answer
	if answer.Protocol != protocol.Version {
		t.Fatalf("answer protocol %d, want %d: the daemon writes its version on every answer to the bridge", answer.Protocol, protocol.Version)
	}
	return answer
}

func neverAsked(t *testing.T) contracts.ApprovalAsker {
	t.Helper()
	return func(_ context.Context, request contracts.ApprovalRequest) contracts.ApprovalAnswer {
		t.Errorf("the operator was asked %+v", request)
		return contracts.ApprovalAnswer{ID: request.ID, Decision: contracts.DecisionAllow}
	}
}

func TestTheBridgeGetsTheAnswerGivenToItsRequest(t *testing.T) {
	ask := func(_ context.Context, request contracts.ApprovalRequest) contracts.ApprovalAnswer {
		return contracts.ApprovalAnswer{ID: request.ID, Decision: contracts.DecisionAllow, Reason: request.Tool + " " + request.Subject}
	}
	answer := bridgeAnswer(t, ask, contracts.ApprovalRequest{ID: "req-9", Tool: "Bash", Subject: "git push", Protocol: protocol.Version})
	if answer.ID != "req-9" || !answer.Allowed() || answer.Reason != "Bash git push" {
		t.Fatalf("answer %+v, want req-9 allowed for what it asked", answer)
	}
}

func TestAnAnswerThatCannotBeDeliveredIsLoggedAsAWarning(t *testing.T) {
	_, dial := served(t, nil)
	conn := dial()
	if err := conn.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	var logged bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	reply(conn, contracts.ApprovalAnswer{ID: "req-40", Decision: contracts.DecisionAllow})
	if !strings.Contains(logged.String(), "level=WARN") || !strings.Contains(logged.String(), "approval answer not delivered") {
		t.Fatalf("log = %q, want a warning that the answer was not delivered", logged.String())
	}
}

func TestDaemonRefusesARequestOfAnotherProtocolVersionOrNone(t *testing.T) {
	cases := map[string]contracts.ApprovalRequest{
		"without a version":     {ID: "req-20", Tool: "Bash", Subject: "git push"},
		"of an unknown version": {ID: "req-20", Tool: "Bash", Subject: "git push", Protocol: protocol.Version + 1},
	}
	for name, request := range cases {
		t.Run(name, func(t *testing.T) {
			answer := bridgeAnswer(t, neverAsked(t), request)
			if answer.ID != "req-20" || answer.Allowed() || answer.Refusal != contracts.RefusalInvalid {
				t.Fatalf("answer %+v, want req-20 refused with the reason that the protocol version differs", answer)
			}
		})
	}
}

func answersToRawAsks(t *testing.T, ask contracts.ApprovalAsker, asks string, count int) []contracts.ApprovalAnswer {
	t.Helper()
	path := runtimetest.SocketPath(t, "bridge.sock")
	serveAt(t, path, ask)
	raw, err := (&net.Dialer{}).DialContext(t.Context(), "unix", path)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() {
		if closeErr := raw.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	if err = raw.SetReadDeadline(time.Now().Add(rawAnswerWait)); err != nil {
		t.Fatalf("set the read deadline: %v", err)
	}
	if _, err = io.WriteString(raw, asks); err != nil {
		t.Fatalf("write asks: %v", err)
	}
	lines := bufio.NewScanner(raw)
	var answers []contracts.ApprovalAnswer
	for len(answers) < count {
		if !lines.Scan() {
			t.Fatalf("%d answers, want %d: %v", len(answers), count, lines.Err())
		}
		event, decodeErr := contracts.DecodeEvent(lines.Bytes())
		if decodeErr != nil {
			t.Fatalf("decode answer: %v", decodeErr)
		}
		answered, ok := event.Body.(contracts.ApprovalAnswerEvent)
		if !ok {
			t.Fatalf("event %+v, want an approval answer", event.Body)
		}
		answers = append(answers, answered.Answer)
	}
	return answers
}

func rawAsk(t *testing.T, id string) string {
	t.Helper()
	request := contracts.ApprovalRequest{ID: id, Tool: "Bash", Subject: "git push", Protocol: protocol.Version}
	line, err := json.Marshal(contracts.Event{Body: contracts.ApprovalAskEvent{Request: request}})
	if err != nil {
		t.Fatalf("encode ask: %v", err)
	}
	return string(line) + "\n"
}

func spoiled(t *testing.T, ask, valid, wrong string) string {
	t.Helper()
	spoiledAsk := strings.Replace(ask, valid, wrong, 1)
	if spoiledAsk == ask {
		t.Fatalf("the wire form of an ask has no %s", valid)
	}
	return spoiledAsk
}

func allowing(_ context.Context, request contracts.ApprovalRequest) contracts.ApprovalAnswer {
	return contracts.ApprovalAnswer{ID: request.ID, Decision: contracts.DecisionAllow}
}

func TestDaemonKeepsTheLinkAfterAMalformedAsk(t *testing.T) {
	valid := rawAsk(t, "req-30")
	malformed := spoiled(t, valid, `\"ID\":\"req-30\"`, `\"ID\":\"\"`)
	answer := answersToRawAsks(t, allowing, malformed+valid, 1)[0]
	if answer.ID != "req-30" || !answer.Allowed() {
		t.Fatalf("answer %+v, want req-30 allowed: the malformed ask must not cut the link", answer)
	}
}

func TestDaemonRefusesAnAskItCannotDecodeWithItsOwnID(t *testing.T) {
	const secret = "4815162342"
	unreadable := spoiled(t, rawAsk(t, "req-10"), `\"Tool\":\"Bash\"`, `\"Tool\":`+secret)
	answers := answersToRawAsks(t, neverAsked(t), unreadable, 1)
	if answer := answers[0]; answer.ID != "req-10" || answer.Allowed() || answer.Refusal != contracts.RefusalInvalid {
		t.Fatalf("answer %+v, want req-10 refused as invalid", answer)
	}
	echotest.RequireNoSecretFragment(t, answers[0].Reason, secret)
}

func TestDaemonRefusesWithAReasonWhenTheSessionHasNoDesk(t *testing.T) {
	answer := bridgeAnswer(t, nil, contracts.ApprovalRequest{ID: "req-11", Tool: "Bash", Subject: "git push", Protocol: protocol.Version})
	if answer.ID != "req-11" || answer.Allowed() || !strings.Contains(answer.Reason, "approval desk") {
		t.Fatalf("answer %+v, want req-11 refused with the reason that the session has no approval desk", answer)
	}
}

func TestTheLinkIsCarriedOverEachConnectionInTurn(t *testing.T) {
	server, dial := served(t, nil)
	link := server.Link()
	if err := link.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"first", "second"} {
		conn := dial()
		events := heard(conn)
		if !link.Send(t.Context(), contracts.Event{Body: contracts.InputEvent{Text: text}}) {
			t.Fatalf("the %s bridge hung up before it took the event", text)
		}
		if event := awaitEvent(t, events); eventview.Of(event).Text != text {
			t.Fatalf("bridge heard %q, want %q", eventview.Of(event).Text, text)
		}
		if err := conn.Write(contracts.Event{Body: contracts.ReplyEvent{Text: text}}); err != nil {
			t.Fatal(err)
		}
		if frame := awaitEvent(t, link.Frames()); eventview.Of(frame).Text != text {
			t.Fatalf("session heard %q, want %q", eventview.Of(frame).Text, text)
		}
		obs.CloseRead(conn)
		select {
		case <-link.Gone():
		case <-time.After(5 * time.Second):
			t.Fatalf("the session never learnt that the %s bridge hung up", text)
		}
	}
}
