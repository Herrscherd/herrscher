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
	quiet := &namedGateway{kind: "telegram"}
	loud := &namedGateway{kind: "lobby"}
	driver := newSessionDriver(newHostMessages(), clitext.NewMessages(), "alpha", []contracts.GatewaySet{{Gateway: quiet}, {Gateway: loud}}, nil, nil, io.Discard)
	driver.levels = map[string]string{"telegram": followAgreement}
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
