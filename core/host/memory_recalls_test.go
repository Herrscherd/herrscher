package host

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/eventwire"
)

func recallLog() *slog.Logger {
	return slog.New(slog.DiscardHandler)
}

func recallEvent(turn string, keys ...string) contracts.Event {
	return recallEventOf("inc", turn, keys...)
}

func recallEventOf(incarnation, turn string, keys ...string) contracts.Event {
	parts := []contracts.InjectedPart{{Part: contracts.ContextIdentity, Tokens: 3}}
	if len(keys) > 0 {
		parts = append(parts, contracts.InjectedPart{Part: contracts.ContextMemory, Keys: keys, Items: countPtr(len(keys))})
	}
	return contracts.Event{T: eventwire.EventReply, Done: true, SessionIncarnation: incarnation, TurnID: turn, Injected: parts}
}

func countPtr(n int) *int {
	return &n
}

func newTestRecalls(t *testing.T) (*memoryRecalls, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), memoryRecallsFile)
	recalls := newMemoryRecalls(path, recallLog())
	recalls.now = func() time.Time { return time.Date(2026, 12, 22, 9, 30, 0, 0, time.UTC) }
	return recalls, path
}

func readRecallsFile(t *testing.T, path string) memoryRecallFile {
	t.Helper()
	stored, err := readMemoryRecallFile(path)
	if err != nil {
		t.Fatalf("read recalls: %v", err)
	}
	return stored
}

func TestRecallsCountEachMemoryOncePerTurn(t *testing.T) {
	recalls, path := newTestRecalls(t)
	recalls.observe(recallEvent("t1", "agents/a", "projects/b"))
	recalls.observe(recallEvent("t2", "agents/a"))
	if err := recalls.flush(context.Background()); err != nil {
		t.Fatalf("flush: %v", err)
	}
	stored := readRecallsFile(t, path)
	if got := stored.Memories["agents/a"].Recalls; got != 2 {
		t.Fatalf("agents/a recalls = %d, want 2", got)
	}
	if got := stored.Memories["projects/b"].Recalls; got != 1 {
		t.Fatalf("projects/b recalls = %d, want 1", got)
	}
	if got := stored.Memories["agents/a"].Last; got != "2026-12-22T09:30:00Z" {
		t.Fatalf("agents/a last = %q, want the observation time", got)
	}
}

func TestRecallsDoNotCountAReplayedTurnTwice(t *testing.T) {
	recalls, path := newTestRecalls(t)
	turn := recallEvent("t1", "agents/a")
	recalls.observe(turn)
	if err := recalls.flush(context.Background()); err != nil {
		t.Fatalf("flush: %v", err)
	}
	recalls.observe(turn)
	if err := recalls.flush(context.Background()); err != nil {
		t.Fatalf("flush after replay: %v", err)
	}
	if got := readRecallsFile(t, path).Memories["agents/a"].Recalls; got != 1 {
		t.Fatalf("recalls after a replay = %d, want 1", got)
	}
}

func TestRecallsDoNotCountAReplayAfterARestart(t *testing.T) {
	recalls, path := newTestRecalls(t)
	turn := recallEvent("t1", "agents/a")
	recalls.observe(turn)
	if err := recalls.flush(context.Background()); err != nil {
		t.Fatalf("flush: %v", err)
	}
	restarted := newMemoryRecalls(path, recallLog())
	restarted.observe(turn)
	if err := restarted.flush(context.Background()); err != nil {
		t.Fatalf("flush after restart: %v", err)
	}
	if got := readRecallsFile(t, path).Memories["agents/a"].Recalls; got != 1 {
		t.Fatalf("recalls after a restart replay = %d, want 1", got)
	}
}

func TestRecallsKeepsPendingCountsUntilTheFlushSucceeds(t *testing.T) {
	recalls, path := newTestRecalls(t)
	recalls.observe(recallEvent("t1", "agents/a"))
	failing := true
	recalls.write = func(path string, raw []byte, mode os.FileMode) error {
		if failing {
			return os.ErrPermission
		}
		return os.WriteFile(path, raw, mode)
	}
	if err := recalls.flush(context.Background()); err == nil {
		t.Fatal("flush succeeded on a failing write")
	}
	failing = false
	if err := recalls.flush(context.Background()); err != nil {
		t.Fatalf("flush after recovery: %v", err)
	}
	if got := readRecallsFile(t, path).Memories["agents/a"].Recalls; got != 1 {
		t.Fatalf("recalls after recovery = %d, want 1", got)
	}
}

func TestRecallsIgnoreATurnWithoutIdentity(t *testing.T) {
	recalls, path := newTestRecalls(t)
	recalls.observe(recallEvent("", "agents/a"))
	if err := recalls.flush(context.Background()); err != nil {
		t.Fatalf("flush: %v", err)
	}
	if _, ok := readRecallsFile(t, path).Memories["agents/a"]; ok {
		t.Fatal("a turn without identity was counted")
	}
}

func TestRecallsIgnoreATurnWithoutMemory(t *testing.T) {
	recalls, path := newTestRecalls(t)
	recalls.observe(recallEvent("t1"))
	if err := recalls.flush(context.Background()); err != nil {
		t.Fatalf("flush: %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("a session without memory wrote the ledger: %v", err)
	}
}

func TestForgetRemovesTheMemoryFromTheLedger(t *testing.T) {
	recalls, path := newTestRecalls(t)
	recalls.observe(recallEvent("t1", "agents/a", "agents/b"))
	if err := recalls.flush(context.Background()); err != nil {
		t.Fatalf("flush: %v", err)
	}
	if err := newMemoryRecalls(path, recallLog()).forget(context.Background(), "agents/a"); err != nil {
		t.Fatalf("forget: %v", err)
	}
	stored := readRecallsFile(t, path)
	if _, ok := stored.Memories["agents/a"]; ok {
		t.Fatal("forgotten memory still counted")
	}
	if got := stored.Memories["agents/b"].Recalls; got != 1 {
		t.Fatalf("other memory recalls = %d, want 1", got)
	}
}

func TestStrippedPartsLeaveNoKeysAndKeepTheCounts(t *testing.T) {
	parts := []contracts.InjectedPart{{Part: contracts.ContextMemory, Keys: []string{"agents/a"}, Items: countPtr(1)}}
	stripped := withoutRecallKeys(parts)
	if stripped[0].Keys != nil || *stripped[0].Items != 1 {
		t.Fatalf("stripped part = %+v, want no keys and the count kept", stripped[0])
	}
	if parts[0].Keys == nil {
		t.Fatal("stripping mutated the event that the ledger still reads")
	}
	raw, err := json.Marshal(stripped)
	if err != nil {
		t.Fatalf("encode stripped parts: %v", err)
	}
	if len(raw) == 0 || containsKeysField(raw) {
		t.Fatalf("stripped parts still encode keys: %s", raw)
	}
}

func containsKeysField(raw []byte) bool {
	var decoded []map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return true
	}
	for _, part := range decoded {
		if _, ok := part["keys"]; ok {
			return true
		}
	}
	return false
}

func TestMemoryRowOfCarriesZeroRecallsWhenNeverRecalled(t *testing.T) {
	row, ok := memoryRowOf(contracts.Node{Key: "agents/a", Kind: contracts.KindProject}, countPtr(0), "")
	if !ok {
		t.Fatal("a listed memory was not listed")
	}
	if row.Recalls == nil || *row.Recalls != 0 || row.LastRecalledAt != "" {
		t.Fatalf("never recalled row = %+v, want 0 recalls and no date", row)
	}
	raw, err := json.Marshal(row)
	if err != nil {
		t.Fatalf("encode row: %v", err)
	}
	if !json.Valid(raw) || containsLastRecalledAt(raw) || !containsRecallsField(raw) {
		t.Fatalf("never recalled row = %s, want recalls 0 and no date", raw)
	}
}

func TestMemoryRowOfOmitsRecallsWhenTheCountIsUnknown(t *testing.T) {
	row, ok := memoryRowOf(contracts.Node{Key: "agents/a", Kind: contracts.KindProject}, nil, "")
	if !ok {
		t.Fatal("a listed memory was not listed")
	}
	raw, err := json.Marshal(row)
	if err != nil {
		t.Fatalf("encode row: %v", err)
	}
	if containsRecallsField(raw) {
		t.Fatalf("row with an unknown count = %s, want no recalls field", raw)
	}
}

func containsRecallsField(raw []byte) bool {
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return true
	}
	_, ok := decoded["recalls"]
	return ok
}

func containsLastRecalledAt(raw []byte) bool {
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return true
	}
	_, ok := decoded["lastRecalledAt"]
	return ok
}

func TestSettleRecallsCountsTheTurnAndHandsItOnWithoutKeys(t *testing.T) {
	recalls, path := newTestRecalls(t)
	driver := &sessionDriver{recalls: recalls}
	settled := driver.settleRecalls(recallEvent("t1", "agents/a"))
	for _, part := range settled.Injected {
		if part.Keys != nil {
			t.Fatalf("settled part %+v still carries keys for the gateways and transcript", part)
		}
	}
	if err := recalls.flush(context.Background()); err != nil {
		t.Fatalf("flush: %v", err)
	}
	if got := readRecallsFile(t, path).Memories["agents/a"].Recalls; got != 1 {
		t.Fatalf("agents/a recalls = %d, want 1", got)
	}
}

func TestForgetFromAnotherProcessLeavesNoGhostAndCountsARecreatedMemory(t *testing.T) {
	daemon, path := newTestRecalls(t)
	daemon.observe(recallEvent("t1", "agents/a"))
	cli := newMemoryRecalls(path, recallLog())
	cli.now = func() time.Time { return time.Date(2026, 12, 22, 9, 31, 0, 0, time.UTC) }
	if err := cli.forget(context.Background(), "agents/a"); err != nil {
		t.Fatalf("forget from the other process: %v", err)
	}
	daemon.now = func() time.Time { return time.Date(2026, 12, 22, 9, 32, 0, 0, time.UTC) }
	daemon.observe(recallEvent("t2", "agents/a"))
	if err := daemon.flush(context.Background()); err != nil {
		t.Fatalf("flush after the forget: %v", err)
	}
	if got := readRecallsFile(t, path).Memories["agents/a"].Recalls; got != 1 {
		t.Fatalf("recreated memory recalls = %d, want 1: the recall before the forget must not survive", got)
	}
}

func TestForgetOfAMemoryNeverRecalledLeavesNoTally(t *testing.T) {
	recalls, path := newTestRecalls(t)
	if err := recalls.forget(context.Background(), "agents/a"); err != nil {
		t.Fatalf("forget: %v", err)
	}
	daemon, _ := newTestRecalls(t)
	daemon.observe(recallEvent("t1", "agents/b"))
	if err := daemon.flush(context.Background()); err != nil {
		t.Fatalf("flush: %v", err)
	}
	if _, ok := readRecallsFile(t, path).Memories["agents/a"]; ok {
		t.Fatal("a forgotten memory gained a tally")
	}
}

func TestRecallsCountTheSameTurnOfTwoIncarnationsTwice(t *testing.T) {
	recalls, path := newTestRecalls(t)
	recalls.observe(recallEventOf("first", "t1", "agents/a"))
	recalls.observe(recallEventOf("second", "t1", "agents/a"))
	if err := recalls.flush(context.Background()); err != nil {
		t.Fatalf("flush: %v", err)
	}
	if got := readRecallsFile(t, path).Memories["agents/a"].Recalls; got != 2 {
		t.Fatalf("recalls of two incarnations at the same turn id = %d, want 2", got)
	}
}

func TestRecallsMarkTheOrchestratorThatCounts(t *testing.T) {
	recalls, path := newTestRecalls(t)
	silent := recallEvent("t1")
	silent.Injected = append(silent.Injected, contracts.InjectedPart{Part: contracts.ContextMemory, Tokens: 4})
	recalls.observe(silent)
	if err := recalls.flush(context.Background()); err != nil {
		t.Fatalf("flush: %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("an orchestrator without counts wrote the ledger: %v", err)
	}
	counting := recallEvent("t2")
	counting.Injected = append(counting.Injected, contracts.InjectedPart{Part: contracts.ContextMemory, Tokens: 4, Items: countPtr(0)})
	recalls.observe(counting)
	if err := recalls.flush(context.Background()); err != nil {
		t.Fatalf("flush after a counted turn: %v", err)
	}
	if !readRecallsFile(t, path).Counted {
		t.Fatal("a counted turn did not mark the ledger as counting")
	}
}

func TestRecallsLeaveAnUnreadableLedgerUntouched(t *testing.T) {
	path := filepath.Join(t.TempDir(), memoryRecallsFile)
	garbage := []byte("{not json")
	if err := os.WriteFile(path, garbage, 0o600); err != nil {
		t.Fatal(err)
	}
	recalls := newMemoryRecalls(path, recallLog())
	recalls.observe(recallEvent("t1", "agents/a"))
	if err := recalls.flush(context.Background()); err == nil {
		t.Fatal("flush succeeded on an unreadable ledger")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(raw, garbage) {
		t.Fatalf("unreadable ledger = %q, want it left as it was", raw)
	}
}

func TestRecallsBoundThePendingTurnsWhileTheLedgerIsUnreadable(t *testing.T) {
	path := filepath.Join(t.TempDir(), memoryRecallsFile)
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	recalls := newMemoryRecalls(path, recallLog())
	for index := range memoryRecallRetained + 100 {
		recalls.observe(recallEvent(fmt.Sprintf("t%d", index), "agents/a"))
	}
	if len(recalls.newTurns) != memoryRecallRetained {
		t.Fatalf("pending turns = %d, want the retained %d", len(recalls.newTurns), memoryRecallRetained)
	}
	if got := len(recalls.deltas["agents/a"].times); got != memoryRecallRetained {
		t.Fatalf("pending recall times = %d, want the retained %d", got, memoryRecallRetained)
	}
}
