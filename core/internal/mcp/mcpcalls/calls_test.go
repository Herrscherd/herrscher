package mcpcalls

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/dayfiles"
)

var callNow = time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC)

func storeIn(t *testing.T) Store {
	t.Helper()
	return Store{Dir: filepath.Join(t.TempDir(), "mcp-calls"), Now: func() time.Time { return callNow }}
}

func call(at time.Time, tool string, count int, agent, session, turn string) Call {
	return Call{Time: at, Tool: tool, Count: count, Agent: agent, Session: session, Turn: turn}
}

func TestRecordWritesEveryCallOnce(t *testing.T) {
	store := storeIn(t)
	if err := store.Record(context.Background(), []Call{call(callNow, "mcp__files__read", 2, "ada", "s1", "t1")}); err != nil {
		t.Fatal(err)
	}
	got, unreadable, err := store.Calls(callNow.Add(-time.Hour), callNow)
	if err != nil || len(unreadable) != 0 || len(got) != 1 || got[0].Count != 2 {
		t.Fatalf("Calls = %+v, %v, %v", got, unreadable, err)
	}
}

func TestRecordDoesNotCountAResumedTurnTwice(t *testing.T) {
	store := storeIn(t)
	first := call(callNow, "mcp__files__read", 1, "ada", "s1", "t1")
	if err := store.Record(context.Background(), []Call{first}); err != nil {
		t.Fatal(err)
	}
	again := first
	again.Time = callNow.Add(dayfiles.Day)
	if err := store.Record(context.Background(), []Call{again}); err != nil {
		t.Fatal(err)
	}
	got, _, err := store.Calls(callNow.Add(-time.Hour), callNow.Add(dayfiles.Day))
	if err != nil || len(got) != 1 {
		t.Fatalf("Calls = %+v, %v", got, err)
	}
}

func TestRecordWritesCallsWithoutTurnEveryTime(t *testing.T) {
	store := storeIn(t)
	loose := call(callNow, "mcp__files__read", 1, "ada", "s1", "")
	if err := store.Record(context.Background(), []Call{loose, loose}); err != nil {
		t.Fatal(err)
	}
	got, _, err := store.Calls(callNow.Add(-time.Hour), callNow)
	if err != nil || len(got) != 2 {
		t.Fatalf("Calls = %+v, %v", got, err)
	}
}

func TestCallsReportsAnUnreadableDayAndKeepsTheOthers(t *testing.T) {
	store := storeIn(t)
	if err := store.Record(context.Background(), []Call{call(callNow, "mcp__files__read", 1, "ada", "s1", "t1")}); err != nil {
		t.Fatal(err)
	}
	yesterday := dayfiles.FileName(callNow.Add(-dayfiles.Day))
	if err := os.WriteFile(filepath.Join(store.Dir, yesterday), make([]byte, dayfiles.MaxFile+1), dayfiles.FileMode); err != nil {
		t.Fatal(err)
	}
	got, unreadable, err := store.Calls(callNow.Add(-2*dayfiles.Day), callNow)
	if err != nil || len(got) != 1 || len(unreadable) != 1 || unreadable[0] != yesterday {
		t.Fatalf("Calls = %+v, %v, %v", got, unreadable, err)
	}
}

func TestUsagesOfSplitsWeekAndTotalAtTheBoundary(t *testing.T) {
	calls := []Call{
		call(callNow.Add(-Week), "mcp__files__read", 1, "ada", "s1", "t1"),
		call(callNow.Add(-Week-time.Second), "mcp__files__read", 4, "ada", "s1", "t2"),
		call(callNow, "mcp__files__read", 2, "ada", "s1", "t3"),
	}
	got := UsagesOf(calls, []string{"files"}, callNow)["files"]
	if len(got) != 1 || got[0].Week != 3 || got[0].Total != 7 || got[0].TopTool != "read" {
		t.Fatalf("UsagesOf = %+v", got)
	}
}

func TestUsagesOfPicksTheFirstToolByNameOnATie(t *testing.T) {
	calls := []Call{
		call(callNow, "mcp__files__write", 1, "ada", "s1", "t1"),
		call(callNow, "mcp__files__read", 1, "ada", "s1", "t2"),
	}
	got := UsagesOf(calls, []string{"files"}, callNow)["files"]
	if len(got) != 1 || got[0].TopTool != "read" {
		t.Fatalf("UsagesOf = %+v", got)
	}
}

func TestUsagesOfLeavesNoTopToolWhenTheWeekIsEmpty(t *testing.T) {
	calls := []Call{call(callNow.Add(-Week-time.Hour), "mcp__files__read", 1, "ada", "s1", "t1")}
	got := UsagesOf(calls, []string{"files"}, callNow)["files"]
	if len(got) != 1 || got[0].Week != 0 || got[0].Total != 1 || got[0].TopTool != "" {
		t.Fatalf("UsagesOf = %+v", got)
	}
}

func TestUsagesOfSkipsOtherServersAndSessionsWithoutAgent(t *testing.T) {
	calls := []Call{
		call(callNow, "mcp__other__read", 1, "ada", "s1", "t1"),
		call(callNow, "mcpToolCall", 1, "ada", "s1", "t2"),
		call(callNow, "mcp__files__read", 1, "", "s1", "t3"),
	}
	if got := UsagesOf(calls, []string{"files"}, callNow); len(got) != 0 {
		t.Fatalf("UsagesOf = %+v", got)
	}
}

func TestUsagesOfSplitsServerNamesHoldingDoubleUnderscore(t *testing.T) {
	calls := []Call{call(callNow, "mcp__my__srv__read", 1, "ada", "s1", "t1")}
	got := UsagesOf(calls, []string{"my", "my__srv"}, callNow)
	if len(got["my__srv"]) != 1 || len(got["my"]) != 0 {
		t.Fatalf("UsagesOf = %+v", got)
	}
}
