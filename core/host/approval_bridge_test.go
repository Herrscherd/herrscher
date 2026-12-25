package host

import (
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
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/internal/approval/consent"
	"github.com/Herrscherd/herrscher/core/internal/control"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/runtimetest"
)

func connectedPair(t *testing.T) (*control.Conn, *control.Conn) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	path := runtimetest.SocketPath(t, "approval.sock")
	listener, err := control.Listen(ctx, path)
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	acceptor := control.Serve(ctx, listener)
	t.Cleanup(func() { obs.CloseRead(acceptor) })
	bridgeSide, err := control.DialContext(ctx, path)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { obs.CloseRead(bridgeSide) })
	daemonSide, ok := <-acceptor.Conns()
	if !ok {
		t.Fatal("the daemon never accepted the bridge")
	}
	t.Cleanup(func() { obs.CloseRead(daemonSide) })
	return daemonSide, bridgeSide
}

func startDaemonSide(t *testing.T, daemonSide *control.Conn, approvals bridgeApprovals) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go serveConn(ctx, daemonSide, nil, make(chan contracts.Event), make(chan struct{}, 1), approvals)
}

func deskApprovals(asker contracts.ApprovalAsker) bridgeApprovals {
	return bridgeApprovals{asker: asker, messages: clitext.NewMessages(), lang: fixedLanguageSource(i18n.English)}
}

func readBridgeAnswers(t *testing.T, bridgeSide *control.Conn) <-chan contracts.ApprovalAnswer {
	t.Helper()
	answers := make(chan contracts.ApprovalAnswer, 4)
	go func() {
		obs.LogCleanup(bridgeSide.Scan(func(event contracts.Event) error {
			var answer contracts.ApprovalAnswer
			if event.T == eventwire.ApprovalAnswerMessage && json.Unmarshal([]byte(event.Value), &answer) == nil {
				answers <- answer
			}
			return nil
		}))
	}()
	return answers
}

func awaitBridgeAnswer(t *testing.T, answers <-chan contracts.ApprovalAnswer) contracts.ApprovalAnswer {
	t.Helper()
	select {
	case answer := <-answers:
		return answer
	case <-time.After(5 * time.Second):
		t.Fatal("the daemon never answered the bridge")
	}
	return contracts.ApprovalAnswer{}
}

func awaitPendingLive(t *testing.T, tab *approvaldesk.Desk, want int) []approvaldesk.Waiting {
	t.Helper()
	var pending []approvaldesk.Waiting
	awaitSignal(t, pollEvery(t, time.Millisecond), fmt.Sprintf("%d approvals are pending", want), func() bool {
		pending = tab.Waiting()
		return len(pending) == want
	})
	return pending
}

func TestDaemonAnswersTheBridgeWithTheOperatorsDecisionForItsSession(t *testing.T) {
	desk, approvalTab, reg := newTestDesk(t)
	daemonSide, bridgeSide := connectedPair(t)
	startDaemonSide(t, daemonSide, deskApprovals(desk.Asker("s1", consent.BridgeBound)))
	answers := readBridgeAnswers(t, bridgeSide)

	request := fmt.Sprintf(`{"ID":"req-9","Tool":"Bash","Subject":"git push","Session":"victim","protocol":%d}`, protocol.Version)
	if err := bridgeSide.Write(contracts.Event{T: eventwire.EventApprovalAsk, Value: request}); err != nil {
		t.Fatalf("write request: %v", err)
	}
	pending := awaitPendingLive(t, approvalTab, 1)
	if pending[0].Session != "s1" {
		t.Fatalf("the request was asked for session %q, want s1: the payload must not choose the session", pending[0].Session)
	}
	if _, err := dispatchText(context.Background(), reg, []string{"approve", "allow", pending[0].ID}); err != nil {
		t.Fatalf("allow: %v", err)
	}

	answer := awaitBridgeAnswer(t, answers)
	if answer.ID != "req-9" || !answer.Allowed() {
		t.Fatalf("answer %+v, want req-9 allowed", answer)
	}
}

func TestDaemonRefusesARequestItCannotDecodeWithItsOwnID(t *testing.T) {
	desk, approvalTab, _ := newTestDesk(t)
	daemonSide, bridgeSide := connectedPair(t)
	startDaemonSide(t, daemonSide, deskApprovals(desk.Asker("s1", consent.BridgeBound)))
	answers := readBridgeAnswers(t, bridgeSide)
	if err := bridgeSide.Write(contracts.Event{T: eventwire.EventApprovalAsk, Value: `{"ID":"req-10","Tool":5}`}); err != nil {
		t.Fatalf("write unreadable request: %v", err)
	}
	answer := awaitBridgeAnswer(t, answers)
	if answer.ID != "req-10" || answer.Allowed() || answer.Reason == "" {
		t.Fatalf("answer %+v, want req-10 refused with a reason", answer)
	}
	if pending := approvalTab.Waiting(); len(pending) != 0 {
		t.Fatalf("pending %+v, want nothing asked of the operator", pending)
	}
}

func TestDaemonRefusesAnUnreadableRequestWithoutEchoingItsNumbers(t *testing.T) {
	desk, approvalTab, _ := newTestDesk(t)
	daemonSide, bridgeSide := connectedPair(t)
	startDaemonSide(t, daemonSide, deskApprovals(desk.Asker("s1", consent.BridgeBound)))
	answers := readBridgeAnswers(t, bridgeSide)
	const secret = "4815162342"
	request := `{"ID":"req-12","Tool":` + secret + `}`
	if err := bridgeSide.Write(contracts.Event{T: eventwire.EventApprovalAsk, Value: request}); err != nil {
		t.Fatalf("write unreadable request: %v", err)
	}
	answer := awaitBridgeAnswer(t, answers)
	if answer.ID != "req-12" || answer.Allowed() || answer.Reason == "" {
		t.Fatalf("answer %+v, want req-12 refused with a reason", answer)
	}
	echotest.RequireNoSecretFragment(t, answer.Reason, secret)
	if pending := approvalTab.Waiting(); len(pending) != 0 {
		t.Fatalf("pending %+v, want nothing asked of the operator", pending)
	}
}

func TestDaemonRefusesARequestOfAnotherProtocolVersionOrNone(t *testing.T) {
	cases := []struct {
		name    string
		id      string
		request string
	}{
		{name: "without a version", id: "req-20", request: `{"ID":"req-20","Tool":"Bash","Subject":"git push"}`},
		{name: "of an unknown version", id: "req-21", request: fmt.Sprintf(`{"ID":"req-21","Tool":"Bash","Subject":"git push","protocol":%d}`, protocol.Version+1)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			desk, approvalTab, _ := newTestDesk(t)
			daemonSide, bridgeSide := connectedPair(t)
			startDaemonSide(t, daemonSide, deskApprovals(desk.Asker("s1", consent.BridgeBound)))
			answers := readBridgeAnswers(t, bridgeSide)
			if err := bridgeSide.Write(contracts.Event{T: eventwire.EventApprovalAsk, Value: tc.request}); err != nil {
				t.Fatalf("write request: %v", err)
			}
			answer := awaitBridgeAnswer(t, answers)
			if answer.ID != tc.id || answer.Allowed() || answer.Refusal != contracts.RefusalInvalid {
				t.Fatalf("answer %+v, want %s refused with the reason that the protocol version differs", answer, tc.id)
			}
			if answer.Protocol != protocol.Version {
				t.Fatalf("answer protocol %d, want %d: the daemon writes its version on every answer to the bridge", answer.Protocol, protocol.Version)
			}
			if pending := approvalTab.Waiting(); len(pending) != 0 {
				t.Fatalf("pending %+v, want nothing asked of the operator", pending)
			}
		})
	}
}

func TestDaemonRefusesWithAReasonWhenTheSessionHasNoDesk(t *testing.T) {
	daemonSide, bridgeSide := connectedPair(t)
	startDaemonSide(t, daemonSide, deskApprovals(nil))
	answers := readBridgeAnswers(t, bridgeSide)
	if err := bridgeSide.Write(contracts.Event{T: eventwire.EventApprovalAsk, Value: fmt.Sprintf(`{"ID":"req-11","Tool":"Bash","Subject":"git push","protocol":%d}`, protocol.Version)}); err != nil {
		t.Fatalf("write request: %v", err)
	}
	answer := awaitBridgeAnswer(t, answers)
	if answer.ID != "req-11" || answer.Allowed() || !strings.Contains(answer.Reason, "approval desk") {
		t.Fatalf("answer %+v, want req-11 refused with the reason that the session has no approval desk", answer)
	}
}
