package host

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/protocol"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/consent"
	"github.com/Herrscherd/herrscher/core/internal/control"
	"github.com/Herrscherd/herrscher/core/internal/obs"
)

type memoryListener struct {
	conns chan net.Conn
	done  chan struct{}
	once  sync.Once
}

func newMemoryListener() *memoryListener {
	return &memoryListener{conns: make(chan net.Conn), done: make(chan struct{})}
}

func (l *memoryListener) Accept() (net.Conn, error) {
	select {
	case conn := <-l.conns:
		return conn, nil
	case <-l.done:
		return nil, net.ErrClosed
	}
}

func (l *memoryListener) Close() error {
	l.once.Do(func() { close(l.done) })
	return nil
}

func (l *memoryListener) Addr() net.Addr { return memoryAddr{} }

func (l *memoryListener) dial() (net.Conn, error) {
	client, server := net.Pipe()
	select {
	case l.conns <- server:
		return client, nil
	case <-l.done:
		return nil, net.ErrClosed
	}
}

type memoryAddr struct{}

func (memoryAddr) Network() string { return "memory" }

func (memoryAddr) String() string { return "memory" }

func TestTheSessionEntryPointRefusesAnUnansweredBridgeQuestionAtItsDeskBound(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		desk, _ := newLongWaitDesk(t)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		listener := newMemoryListener()
		defer obs.CloseRead(listener)
		startSessionEntry(ctx, desk, control.Serve(ctx, listener))

		bridge, err := listener.dial()
		if err != nil {
			t.Fatalf("dial: %v", err)
		}
		defer obs.CloseRead(bridge)
		req := contracts.ApprovalRequest{ID: "req-entry", Tool: "Bash", Subject: "git push"}
		sendBridgeQuestion(t, bridge, req)

		answers := scanBridgeAnswers(bridge)
		select {
		case answer := <-answers:
			if answer.ID != req.ID || answer.Allowed() {
				t.Fatalf("an unanswered bridge question must be refused, got %+v", answer)
			}
		case <-time.After(consent.BridgeBound + time.Second):
			t.Fatal("the session never answered the bridge within the desk bound")
		}
		if (approvalSessions{sessions: desk.sessions}).Agreed("s1", approval.Request{Tool: "Bash", Subject: "git push"}) {
			t.Fatal("an unanswered bridge question recorded a rule")
		}
	})
}

func TestTheBridgeOfASessionGetsTheOperatorsDecisionAndNeverChoosesTheSession(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		desk, approvalTab, reg := newTestDesk(t)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		listener := newMemoryListener()
		defer obs.CloseRead(listener)
		startSessionEntry(ctx, desk, control.Serve(ctx, listener))
		bridge, err := listener.dial()
		if err != nil {
			t.Fatalf("dial: %v", err)
		}
		defer obs.CloseRead(bridge)

		request := fmt.Sprintf(`{"ID":"req-9","Tool":"Bash","Subject":"git push","Session":"victim","protocol":%d}`, protocol.Version)
		writeBridgeQuestion(t, bridge, request)
		pending := awaitPendingLive(t, approvalTab, 1)
		if pending[0].Session != "s1" {
			t.Fatalf("the request was asked for session %q, want s1: the payload must not choose the session", pending[0].Session)
		}
		answers := scanBridgeAnswers(bridge)
		if _, err := dispatchText(ctx, reg, []string{"approve", "allow", pending[0].ID}); err != nil {
			t.Fatalf("allow: %v", err)
		}
		if answer := <-answers; answer.ID != "req-9" || !answer.Allowed() {
			t.Fatalf("answer %+v, want req-9 allowed", answer)
		}
	})
}

func startSessionEntry(ctx context.Context, desk testDesk, acc *control.Acceptor) {
	gw := &fanRecorder{}
	go runSession(ctx, desk.sessions, acc, desk.Broker, driverNeeds{
		name:      "s1",
		following: followedBy(contracts.GatewaySet{Gateway: gw, Reader: gw}),
		warnings:  io.Discard,
	})
}

func sendBridgeQuestion(t *testing.T, bridge net.Conn, req contracts.ApprovalRequest) {
	t.Helper()
	req.Protocol = protocol.Version
	payload, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	writeBridgeQuestion(t, bridge, string(payload))
}

func writeBridgeQuestion(t *testing.T, bridge net.Conn, request string) {
	t.Helper()
	if err := control.WriteEvent(bridge, contracts.Event{T: eventwire.EventApprovalAsk, Value: request}); err != nil {
		t.Fatalf("write question: %v", err)
	}
}

func scanBridgeAnswers(bridge net.Conn) <-chan contracts.ApprovalAnswer {
	answers := make(chan contracts.ApprovalAnswer, 1)
	go func() {
		obs.LogCleanup(control.ScanEvents(bridge, func(event contracts.Event) error {
			var answer contracts.ApprovalAnswer
			if event.T == eventwire.ApprovalAnswerMessage && json.Unmarshal([]byte(event.Value), &answer) == nil {
				answers <- answer
			}
			return nil
		}))
	}()
	return answers
}
