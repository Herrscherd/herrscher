package host

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/connectors"
)

func TestAPendingRecordLeftByAStopIsDroppedAtRestart(t *testing.T) {
	dir := t.TempDir()
	ledger := newOperatorPostLedger(dir)
	if _, err := ledger.reserve([]operatorPostRecord{{Gateway: "chat", Conversation: "room-1"}}); err != nil {
		t.Fatalf("reserve: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, connectors.OperatorPostsFile)); err != nil {
		t.Fatalf("the reserved conversation is not noted: %v", err)
	}

	if _, err := ledger.withdrawLeft(context.Background(), nil, nil); err != nil {
		t.Fatalf("withdrawLeft: %v", err)
	}

	if _, err := os.Stat(filepath.Join(dir, connectors.OperatorPostsFile)); !os.IsNotExist(err) {
		t.Fatalf("the pending record survived the restart: %v", err)
	}
}

func TestSettleReplacesTheReservedRecordWithThePostedMessage(t *testing.T) {
	dir := t.TempDir()
	ledger := newOperatorPostLedger(dir)
	reserved, err := ledger.reserve([]operatorPostRecord{{Gateway: "chat", Conversation: "room-1"}})
	if err != nil {
		t.Fatalf("reserve: %v", err)
	}
	if settleErr := ledger.settle(reserved, []operatorPost{{conv: contracts.Conversation{Gateway: "chat", ID: "room-1"}, id: "msg-9", token: newRecordToken()}}); settleErr != nil {
		t.Fatalf("settle: %v", settleErr)
	}

	records, err := ledger.load()
	if err != nil || len(records) != 1 || records[0].Message != "msg-9" {
		t.Fatalf("records after settle = %+v, %v, want the posted message only", records, err)
	}
}

func TestALedgerWithAnEntryWithoutATokenIsRefusedAndKeptAsItIs(t *testing.T) {
	dir := t.TempDir()
	ledger := newOperatorPostLedger(dir)
	raw := []byte(`[{"gateway":"chat","conversation":"c1","message":"private-5"}]`)
	if err := os.WriteFile(ledger.path, raw, 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	if err := ledger.verify(); !errors.Is(err, errLedgerEntryWithoutToken) {
		t.Fatalf("verify = %v, want errLedgerEntryWithoutToken", err)
	}
	if _, err := ledger.reserve([]operatorPostRecord{{Gateway: "chat", Conversation: "c2"}}); !errors.Is(err, errLedgerEntryWithoutToken) {
		t.Fatalf("reserve = %v, want errLedgerEntryWithoutToken", err)
	}
	if err := ledger.settle(nil, nil); !errors.Is(err, errLedgerEntryWithoutToken) {
		t.Fatalf("settle = %v, want errLedgerEntryWithoutToken", err)
	}
	if err := ledger.forgetTokens([]string{"t-any"}); !errors.Is(err, errLedgerEntryWithoutToken) {
		t.Fatalf("forgetTokens = %v, want errLedgerEntryWithoutToken", err)
	}
	if _, err := ledger.withdrawLeft(context.Background(), nil, nil); !errors.Is(err, errLedgerEntryWithoutToken) {
		t.Fatalf("withdrawLeft = %v, want errLedgerEntryWithoutToken", err)
	}

	got, err := os.ReadFile(ledger.path)
	if err != nil || !bytes.Equal(got, raw) {
		t.Fatalf("the ledger after the refusals = %q, %v, want it kept as it was", got, err)
	}
}
