package operatorpost_test

import (
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"

	"github.com/Herrscherd/herrscher/core/internal/operatorpost"
)

func TestAPostOfACutGatewayStaysInTheLedgerUntilItIsOnAgain(t *testing.T) {
	dir := t.TempDir()
	note(
		t, dir,
		operatorpost.Record{Gateway: "chat", Conversation: "room", Message: "m-1", Token: "t-operator", Abandon: turnInterrupted("wait-1")},
	)
	operator := &desk{}
	cut := func(kind string) bool { return kind == "chat" }

	restartWith(t, ledgerIn(dir, discard()), operatorpost.Restart{Gateways: []gateway.Gateway{operator}, Cut: cut})

	if len(operator.withdrawn) != 0 || operator.timesAbandoned() != 0 {
		t.Fatalf("a cut gateway received withdrawn=%v said=%v, want nothing", operator.withdrawn, operator.said)
	}
	kept := noted(t, dir)
	if len(kept) != 1 || kept[0].Message != "m-1" || kept[0].Attempts != 0 {
		t.Fatalf("ledger while cut = %+v, want the post m-1 kept with no attempt counted", kept)
	}

	restartWith(t, ledgerIn(dir, discard()), operatorpost.Restart{Gateways: []gateway.Gateway{operator}})

	if !slices.Equal(operator.withdrawn, []contracts.MessageID{"m-1"}) || operator.timesAbandoned() != 1 {
		t.Fatalf("after switching on: withdrawn=%v abandoned=%d, want m-1 withdrawn and the wait abandoned once", operator.withdrawn, operator.timesAbandoned())
	}
	if left := noted(t, dir); len(left) != 0 {
		t.Fatalf("ledger after switching on = %+v, want none", left)
	}
}
