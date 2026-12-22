package host

import (
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/eventwire"
)

func recallLog() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func recallEvent(incarnation, turn string, keys ...string) contracts.Event {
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
	recalls.observe(recallEvent("inc", "t1", "agents/a", "projects/b"))
	recalls.observe(recallEvent("inc", "t2", "agents/a"))
	if err := recalls.flush(); err != nil {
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
	turn := recallEvent("inc", "t1", "agents/a")
	recalls.observe(turn)
	if err := recalls.flush(); err != nil {
		t.Fatalf("flush: %v", err)
	}
	recalls.observe(turn)
	if err := recalls.flush(); err != nil {
		t.Fatalf("flush after replay: %v", err)
	}
	if got := readRecallsFile(t, path).Memories["agents/a"].Recalls; got != 1 {
		t.Fatalf("recalls after a replay = %d, want 1", got)
	}
}

func TestRecallsDoNotCountAReplayAfterARestart(t *testing.T) {
	recalls, path := newTestRecalls(t)
	turn := recallEvent("inc", "t1", "agents/a")
	recalls.observe(turn)
	if err := recalls.flush(); err != nil {
		t.Fatalf("flush: %v", err)
	}
	restarted := newMemoryRecalls(path, recallLog())
	restarted.observe(turn)
	if err := restarted.flush(); err != nil {
		t.Fatalf("flush after restart: %v", err)
	}
	if got := readRecallsFile(t, path).Memories["agents/a"].Recalls; got != 1 {
		t.Fatalf("recalls after a restart replay = %d, want 1", got)
	}
}

func TestRecallsKeepsPendingCountsUntilTheFlushSucceeds(t *testing.T) {
	recalls, path := newTestRecalls(t)
	recalls.observe(recallEvent("inc", "t1", "agents/a"))
	failing := true
	recalls.write = func(path string, raw []byte, mode os.FileMode) error {
		if failing {
			return os.ErrPermission
		}
		return os.WriteFile(path, raw, mode)
	}
	if err := recalls.flush(); err == nil {
		t.Fatal("flush succeeded on a failing write")
	}
	failing = false
	if err := recalls.flush(); err != nil {
		t.Fatalf("flush after recovery: %v", err)
	}
	if got := readRecallsFile(t, path).Memories["agents/a"].Recalls; got != 1 {
		t.Fatalf("recalls after recovery = %d, want 1", got)
	}
}

func TestRecallsIgnoreATurnWithoutIdentity(t *testing.T) {
	recalls, path := newTestRecalls(t)
	recalls.observe(recallEvent("inc", "", "agents/a"))
	if err := recalls.flush(); err != nil {
		t.Fatalf("flush: %v", err)
	}
	if _, ok := readRecallsFile(t, path).Memories["agents/a"]; ok {
		t.Fatal("a turn without identity was counted")
	}
}

func TestRecallsIgnoreATurnWithoutMemory(t *testing.T) {
	recalls, path := newTestRecalls(t)
	recalls.observe(recallEvent("inc", "t1"))
	if err := recalls.flush(); err != nil {
		t.Fatalf("flush: %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("a session without memory wrote the ledger: %v", err)
	}
}

func TestForgetRemovesTheMemoryFromTheLedger(t *testing.T) {
	recalls, path := newTestRecalls(t)
	recalls.observe(recallEvent("inc", "t1", "agents/a", "agents/b"))
	if err := recalls.flush(); err != nil {
		t.Fatalf("flush: %v", err)
	}
	if err := newMemoryRecalls(path, recallLog()).forget("agents/a"); err != nil {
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
	if string(raw) == "" || containsKeysField(raw) {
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
	row, ok := memoryRowOf(contracts.Node{Key: "agents/a", Kind: contracts.KindProject}, memoryRecallTally{})
	if !ok {
		t.Fatal("a listed memory was not listed")
	}
	if row.Recalls != 0 || row.LastRecalledAt != "" {
		t.Fatalf("never recalled row = %+v, want 0 recalls and no date", row)
	}
	raw, err := json.Marshal(row)
	if err != nil {
		t.Fatalf("encode row: %v", err)
	}
	if !json.Valid(raw) || containsLastRecalledAt(raw) {
		t.Fatalf("never recalled row encodes a date: %s", raw)
	}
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
	settled := driver.settleRecalls(recallEvent("inc", "t1", "agents/a"))
	for _, part := range settled.Injected {
		if part.Keys != nil {
			t.Fatalf("settled part %+v still carries keys for the gateways and transcript", part)
		}
	}
	if err := recalls.flush(); err != nil {
		t.Fatalf("flush: %v", err)
	}
	if got := readRecallsFile(t, path).Memories["agents/a"].Recalls; got != 1 {
		t.Fatalf("agents/a recalls = %d, want 1", got)
	}
}
