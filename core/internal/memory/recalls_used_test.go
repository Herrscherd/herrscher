package memory_test

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func memoryBlockReply(incarnation, turn string, tokens int, keys ...string) contracts.Event {
	count := len(keys)
	return contracts.Event{SessionIncarnation: incarnation, TurnID: turn, Body: contracts.ReplyEvent{Injected: []contracts.InjectedPart{
		{Part: contracts.ContextIdentity, Tokens: 3, Keys: []string{"identity"}},
		{Part: contracts.ContextMemory, Tokens: tokens, Keys: keys, Items: &count},
	}}}
}

func usedOf(t *testing.T, ledger *heldLedger) int {
	t.Helper()
	if ledger.counts.Used == nil {
		t.Fatal("the ledger holds no used tokens")
	}
	return *ledger.counts.Used
}

func TestTheLedgerKeepsTheSizeOfTheLastMemoryBlock(t *testing.T) {
	ledger, at := &heldLedger{}, morning()
	recalls := recallsOver(ledger, at)
	recalls.Observe(memoryBlockReply("inc", "t1", 120, "agents/a"))
	recalls.Observe(memoryBlockReply("inc", "t2", 80, "agents/a"))
	flushed(t, recalls)
	if got := usedOf(t, ledger); got != 80 {
		t.Fatalf("used tokens = %d, want the last block 80", got)
	}
}

func TestAReplayedTurnChangesNoUsedTokens(t *testing.T) {
	ledger, at := &heldLedger{}, morning()
	recalls := recallsOver(ledger, at)
	recalls.Observe(memoryBlockReply("inc", "t1", 120, "agents/a"))
	recalls.Observe(memoryBlockReply("inc", "t2", 80, "agents/a"))
	recalls.Observe(memoryBlockReply("inc", "t2", 999, "agents/a"))
	flushed(t, recalls)
	if got := usedOf(t, ledger); got != 80 {
		t.Fatalf("used tokens = %d, want 80 after a replay", got)
	}
}

func TestATurnWithoutAMemoryBlockKeepsTheUsedTokens(t *testing.T) {
	ledger, at := &heldLedger{}, morning()
	recalls := recallsOver(ledger, at)
	recalls.Observe(memoryBlockReply("inc", "t1", 120, "agents/a"))
	recalls.Observe(memoryBlockReply("inc", "t2", 0))
	flushed(t, recalls)
	if got := usedOf(t, ledger); got != 120 {
		t.Fatalf("used tokens = %d, want 120 kept from the last block", got)
	}
}

func TestNoTurnReceivingAMemoryBlockLeavesTheUsedTokensUnknown(t *testing.T) {
	ledger, at := &heldLedger{}, morning()
	recalls := recallsOver(ledger, at)
	recalls.Observe(memoryBlockReply("inc", "t1", 0))
	flushed(t, recalls)
	if ledger.counts.Used != nil {
		t.Fatalf("used tokens = %d, want none", *ledger.counts.Used)
	}
}
