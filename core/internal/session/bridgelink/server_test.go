package bridgelink

import (
	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/echotest"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/protocol"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/control"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/runtimetest"
)

func served(t *testing.T, ask contracts.ApprovalAsker) (*Server, func() *control.Conn) {
	t.Helper()
	path := runtimetest.SocketPath(t, "bridge.sock")
	listener, err := control.Listen(t.Context(), path)
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	acceptor := control.Serve(t.Context(), listener)
	t.Cleanup(func() { obs.CloseRead(acceptor) })
	server := NewServer(Approvals{Ask: ask, Messages: clitext.NewMessages(), Language: func() i18n.Language { return i18n.English }})
	go server.Serve(t.Context(), acceptor.Conns())
	return server, func() *control.Conn {
		conn, dialErr := control.DialContext(t.Context(), path)
		if dialErr != nil {
			t.Fatalf("dial: %v", dialErr)
		}
		t.Cleanup(func() { obs.CloseRead(conn) })
		return conn
	}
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

func bridgeAnswer(t *testing.T, ask contracts.ApprovalAsker, request string) contracts.ApprovalAnswer {
	t.Helper()
	_, dial := served(t, ask)
	conn := dial()
	events := heard(conn)
	if err := conn.Write(contracts.Event{T: contracts.EventApprovalAsk, Value: request}); err != nil {
		t.Fatalf("write request: %v", err)
	}
	event := awaitEvent(t, events)
	if event.T != eventwire.ApprovalAnswerMessage {
		t.Fatalf("event %q, want an approval answer", event.T)
	}
	var answer contracts.ApprovalAnswer
	if err := json.Unmarshal([]byte(event.Value), &answer); err != nil {
		t.Fatal(err)
	}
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
	answer := bridgeAnswer(t, ask, fmt.Sprintf(`{"ID":"req-9","Tool":"Bash","Subject":"git push","protocol":%d}`, protocol.Version))
	if answer.ID != "req-9" || !answer.Allowed() || answer.Reason != "Bash git push" {
		t.Fatalf("answer %+v, want req-9 allowed for what it asked", answer)
	}
}

func TestDaemonRefusesARequestItCannotDecodeWithItsOwnID(t *testing.T) {
	answer := bridgeAnswer(t, neverAsked(t), `{"ID":"req-10","Tool":5}`)
	if answer.ID != "req-10" || answer.Allowed() || answer.Reason == "" {
		t.Fatalf("answer %+v, want req-10 refused with a reason", answer)
	}
}

func TestDaemonRefusesAnUnreadableRequestWithoutEchoingItsNumbers(t *testing.T) {
	const secret = "4815162342"
	answer := bridgeAnswer(t, neverAsked(t), `{"ID":"req-12","Tool":`+secret+`}`)
	if answer.ID != "req-12" || answer.Allowed() || answer.Reason == "" {
		t.Fatalf("answer %+v, want req-12 refused with a reason", answer)
	}
	echotest.RequireNoSecretFragment(t, answer.Reason, secret)
}

func TestDaemonRefusesARequestOfAnotherProtocolVersionOrNone(t *testing.T) {
	cases := map[string]string{
		"without a version":     `{"ID":"req-20","Tool":"Bash","Subject":"git push"}`,
		"of an unknown version": fmt.Sprintf(`{"ID":"req-20","Tool":"Bash","Subject":"git push","protocol":%d}`, protocol.Version+1),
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

func TestDaemonRefusesWithAReasonWhenTheSessionHasNoDesk(t *testing.T) {
	answer := bridgeAnswer(t, nil, fmt.Sprintf(`{"ID":"req-11","Tool":"Bash","Subject":"git push","protocol":%d}`, protocol.Version))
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
