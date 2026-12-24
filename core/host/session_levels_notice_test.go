//go:build !windows

package host

import (
	"context"
	"io"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestAgreementsLevelKeepsOperatorNoticeOutOfTheLedger(t *testing.T) {
	ledger := newOperatorPostLedger(t.TempDir())
	quiet := &namedGateway{kind: "chat"}
	loud := &namedGateway{kind: "lobby"}
	driver := newSessionDriver(clitext.NewMessages(), clitext.NewMessages(), "alpha", []contracts.GatewaySet{{Gateway: quiet}, {Gateway: loud}}, nil, nil, io.Discard)
	driver.levels = map[string]string{"chat": followAgreement}
	table := &sessionTable{m: map[string]*sessionDriver{"alpha": driver}}

	forget := table.tellGatewaysRecorded(context.Background(), "alpha", contracts.Notice{Code: contracts.CodeMCPSignInRequired}, turnInterrupted("wait-level"), ledger)
	recorded, err := ledger.load()
	if err != nil || len(recorded) != 1 || recorded[0].Gateway != "lobby" {
		t.Fatalf("ledger = %+v, err %v, want only the all-level gateway's notice reserved", recorded, err)
	}
	forget(context.Background())

	if got := len(quiet.received()); got != 0 {
		t.Fatalf("agreements gateway received %d operator notices, want 0: %v", got, quiet.received())
	}
	if got := len(loud.received()); got != 1 {
		t.Fatalf("all-level gateway received %d operator notices, want 1: %v", got, loud.received())
	}
}

type namedOperatorGateway struct {
	operatorGateway

	kind string
}

func (g *namedOperatorGateway) Manifest() contracts.Manifest {
	return contracts.Manifest{Kind: g.kind}
}

func TestAgreementsLevelKeepsOperatorLinkOutOfReach(t *testing.T) {
	ledger := newOperatorPostLedger(t.TempDir())
	quiet := &namedOperatorGateway{kind: "chat"}
	loud := &namedOperatorGateway{kind: "lobby"}
	driver := newSessionDriver(clitext.NewMessages(), clitext.NewMessages(), "alpha", []contracts.GatewaySet{{Gateway: quiet}, {Gateway: loud}}, nil, nil, io.Discard)
	driver.levels = map[string]string{"chat": followAgreement}
	table := &sessionTable{m: map[string]*sessionDriver{"alpha": driver}}

	withdraw, landed, err := table.postToOperator(context.Background(), "alpha", contracts.Notice{Code: contracts.CodeMCPSignInRequired}, turnInterrupted("link-level"), ledger)
	if err != nil || !landed {
		t.Fatalf("postToOperator landed %v, err %v, want the all-level gateway to receive the link", landed, err)
	}
	withdraw(context.Background())

	if private, _ := quiet.operatorPosts(); len(private) != 0 {
		t.Fatalf("agreements gateway received %d operator links, want 0: %v", len(private), private)
	}
	if private, _ := loud.operatorPosts(); len(private) != 1 {
		t.Fatalf("all-level gateway received %d operator links, want 1: %v", len(private), private)
	}

	quietOnly := &sessionDriver{name: "beta", levels: map[string]string{"chat": followAgreement}, gateways: []contracts.GatewaySet{{Gateway: &namedOperatorGateway{kind: "chat"}}}}
	if quietOnly.postsForOperator() {
		t.Fatal("a session whose only operator gateway is at agreements level reports that it reaches the operator, want false")
	}
}
