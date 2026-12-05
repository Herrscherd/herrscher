package host

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/connectors"
)

func TestAPendingRecordLeftByAStopIsDroppedAtRestart(t *testing.T) {
	dir := t.TempDir()
	ledger := newOperatorPostLedger(dir)
	ledger.reserve([]operatorPostRecord{{Gateway: "chat", Conversation: "room-1"}})
	if _, err := os.Stat(filepath.Join(dir, connectors.OperatorPostsFile)); err != nil {
		t.Fatalf("the reserved conversation is not noted: %v", err)
	}

	ledger.withdrawLeft(context.Background(), nil)

	if _, err := os.Stat(filepath.Join(dir, connectors.OperatorPostsFile)); !os.IsNotExist(err) {
		t.Fatalf("the pending record survived the restart: %v", err)
	}
}

func TestSettleReplacesTheReservedRecordWithThePostedMessage(t *testing.T) {
	dir := t.TempDir()
	ledger := newOperatorPostLedger(dir)
	reserved := ledger.reserve([]operatorPostRecord{{Gateway: "chat", Conversation: "room-1"}})
	ledger.settle(reserved, []operatorPost{{conv: contracts.Conversation{Gateway: "chat", ID: "room-1"}, id: "msg-9", token: newRecordToken()}})

	records, err := ledger.load()
	if err != nil || len(records) != 1 || records[0].Message != "msg-9" {
		t.Fatalf("records after settle = %+v, %v, want the posted message only", records, err)
	}
}
