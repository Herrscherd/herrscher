//go:build !windows

package host

import (
	"errors"
	"io"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func operatorTableIn(t *testing.T, window state.QuietHours, gateway contracts.Gateway) *sessionTable {
	t.Helper()
	driver := newSessionDriver(clitext.NewMessages(), clitext.NewMessages(), "alpha", []contracts.GatewaySet{{Gateway: gateway}}, nil, nil, io.Discard)
	driver.quiet = noticeGate{store: storeWithWindow(t, window), now: quietNoon}
	return &sessionTable{m: map[string]*sessionDriver{"alpha": driver}}
}

func TestQuietWindowKeepsConnectorNoticesFromReachingTheOperator(t *testing.T) {
	gateway := &namedOperatorGateway{kind: "chat"}
	table := operatorTableIn(t, windowAroundNoon(), gateway)

	if _, _, err := table.postToOperator(t.Context(), "alpha", contracts.Notice{Code: contracts.CodeConnectorNotice}, abandonedWait{}, newOperatorPostLedger(t.TempDir())); !errors.Is(err, errHeldByQuietWindow) {
		t.Fatalf("the held connector notice reports %v, want the quiet-window hold", err)
	}

	if private, _ := gateway.operatorPosts(); len(private) != 0 {
		t.Fatalf("the operator received %d connector notices during the quiet window: %v", len(private), private)
	}
}

func TestOutsideTheQuietWindowConnectorNoticesReachTheOperator(t *testing.T) {
	gateway := &namedOperatorGateway{kind: "chat"}
	table := operatorTableIn(t, windowAfterNoon(), gateway)

	_, landed, err := table.postToOperator(t.Context(), "alpha", contracts.Notice{Code: contracts.CodeConnectorNotice}, abandonedWait{}, newOperatorPostLedger(t.TempDir()))
	if err != nil || !landed {
		t.Fatalf("the connector notice landed %v with %v outside the quiet window, want it posted", landed, err)
	}
	if private, _ := gateway.operatorPosts(); len(private) != 1 {
		t.Fatalf("the operator received %d connector notices outside the quiet window, want 1", len(private))
	}
}

func abandonedRecord(code contracts.Code) operatorPostRecord {
	return operatorPostRecord{Gateway: "chat", Conversation: "chan-1", Abandon: abandonedWait{ID: "wait-1", Lang: i18n.English, Code: code}}
}

func TestQuietWindowHoldsTheAbandonedTurnRepostAfterARestart(t *testing.T) {
	gateway := &namedOperatorGateway{kind: "chat"}
	quiet := noticeGate{store: storeWithWindow(t, windowAroundNoon()), now: quietNoon}

	abandonLeftPost(t.Context(), []Deps{{Gateway: gateway}}, abandonedRecord(contracts.CodeTurnInterrupted), quiet)

	if private, _ := gateway.operatorPosts(); len(private) != 0 {
		t.Fatalf("the abandoned turn was re-posted %d times during the quiet window", len(private))
	}
}

func TestQuietWindowStillLetsTheAbandonedSignInRepostThrough(t *testing.T) {
	gateway := &namedOperatorGateway{kind: "chat"}
	quiet := noticeGate{store: storeWithWindow(t, windowAroundNoon()), now: quietNoon}

	abandonLeftPost(t.Context(), []Deps{{Gateway: gateway}}, abandonedRecord(contracts.CodeMCPSignInRequired), quiet)

	if private, _ := gateway.operatorPosts(); len(private) != 1 {
		t.Fatalf("the abandoned sign-in was re-posted %d times during the quiet window, want 1", len(private))
	}
}

func TestQuietWindowHoldsRecordedTurnPostsToTheGateway(t *testing.T) {
	gateway := newNoticeGateway()
	_, driver := quietDriver(t, windowAroundNoon(), gateway)

	posts := driver.postRecordedToGateways(t.Context(), driver.gateways, contracts.Notice{Code: contracts.CodeTurnInterrupted}, abandonedWait{ID: "wait-1", Code: contracts.CodeTurnInterrupted})

	if len(posts) != 0 || len(gateway.delivered) != 0 {
		t.Fatalf("a turn notice was recorded to the gateway during the quiet window: posts %v, delivered %d", posts, len(gateway.delivered))
	}
}
