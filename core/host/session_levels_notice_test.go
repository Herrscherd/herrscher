//go:build !windows

package host

import (
	"context"
	"io"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/audience"
)

func TestAgreementsLevelKeepsOperatorNoticeOutOfTheLedger(t *testing.T) {
	dir := t.TempDir()
	ledger := operatorLedgerIn(dir)
	muted := &namedGateway{kind: "chat"}
	loud := &namedGateway{kind: "lobby"}
	driver := newSessionDriver(clitext.NewMessages(), "alpha", []contracts.GatewaySet{{Gateway: muted}, {Gateway: loud}}, nil, nil, io.Discard)
	holdChatToAgreements(driver)
	table := &sessionTable{m: map[string]*sessionDriver{"alpha": driver}}

	forget := table.tellGatewaysRecorded(context.Background(), "alpha", contracts.Notice{Code: contracts.CodeMCPSignInRequired}, turnInterrupted("wait-level"), ledger)
	recorded := notedPosts(t, dir)
	if len(recorded) != 1 || recorded[0].Gateway != "lobby" {
		t.Fatalf("ledger = %+v, want only the all-level gateway's notice reserved", recorded)
	}
	forget(context.Background())

	if got := len(muted.received()); got != 0 {
		t.Fatalf("agreements gateway received %d operator notices, want 0: %v", got, muted.received())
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
	dir := t.TempDir()
	ledger := operatorLedgerIn(dir)
	muted := &namedOperatorGateway{kind: "chat"}
	loud := &namedOperatorGateway{kind: "lobby"}
	driver := newSessionDriver(clitext.NewMessages(), "alpha", []contracts.GatewaySet{{Gateway: muted}, {Gateway: loud}}, nil, nil, io.Discard)
	holdChatToAgreements(driver)
	table := &sessionTable{m: map[string]*sessionDriver{"alpha": driver}}

	withdraw, landed, err := table.postToOperator(context.Background(), "alpha", contracts.Notice{Code: contracts.CodeMCPSignInRequired}, turnInterrupted("link-level"), ledger)
	if err != nil || !landed {
		t.Fatalf("postToOperator landed %v, err %v, want the all-level gateway to receive the link", landed, err)
	}
	withdraw(context.Background())

	if private, _ := muted.operatorPosts(); len(private) != 0 {
		t.Fatalf("agreements gateway received %d operator links, want 0: %v", len(private), private)
	}
	if private, _ := loud.operatorPosts(); len(private) != 1 {
		t.Fatalf("all-level gateway received %d operator links, want 1: %v", len(private), private)
	}

	quietOnly := delivering(&sessionDriver{name: "beta", audience: audience.New("", audience.Following{Gateways: []contracts.GatewaySet{{Gateway: &namedOperatorGateway{kind: "chat"}}}, Levels: map[string]string{"chat": audience.LevelAgreements}})})
	if quietOnly.postsForOperator() {
		t.Fatal("a session whose only operator gateway is at agreements level reports that it reaches the operator, want false")
	}
}
