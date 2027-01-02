package mcpcmd_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpcalls"
)

type callsEntry struct {
	Name       string           `json:"name"`
	Calls      []mcpcalls.Usage `json:"calls"`
	Unreadable []string         `json:"calls_unreadable_days"`
}

func listedCalls(t *testing.T, desk *desk, server string) callsEntry {
	t.Helper()
	out, err := desk.runJSON(t, "list", nil)
	if err != nil {
		t.Fatal(err)
	}
	var entries []callsEntry
	if err := json.Unmarshal([]byte(out), &entries); err != nil {
		t.Fatalf("list is not JSON: %v\n%s", err, out)
	}
	for _, entry := range entries {
		if entry.Name == server {
			return entry
		}
	}
	t.Fatalf("list holds no %q: %s", server, out)
	return callsEntry{}
}

func callOf(tool, agent string, ago time.Duration, count int) mcpcalls.Call {
	return mcpcalls.Call{Time: time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC).Add(-ago), Tool: tool, Count: count, Agent: agent, Session: "s", Turn: "t"}
}

func TestMCPListCountsTheWeekAndTheTotalOfEachAgent(t *testing.T) {
	desk := deskOf(t, setup{calls: []mcpcalls.Call{
		callOf("mcp__shared__read", knownAgent, 24*time.Hour, 2),
		callOf("mcp__shared__read", knownAgent, 10*24*time.Hour, 1),
	}}, stdioServer("shared")).used(t, "shared")
	got := listedCalls(t, desk, "shared")
	if len(got.Calls) != 1 || got.Calls[0].Agent != knownAgent || got.Calls[0].Week != 2 || got.Calls[0].Total != 3 || got.Calls[0].TopTool != "read" {
		t.Fatalf("calls = %+v, want %s with week 2, total 3", got.Calls, knownAgent)
	}
}

func TestMCPListGivesAZeroRowToAnAgentKeepingTheServerWithoutCalls(t *testing.T) {
	desk := deskOf(t, setup{}, stdioServer("shared")).used(t, "shared")
	got := listedCalls(t, desk, "shared")
	if len(got.Calls) != 1 || got.Calls[0].Agent != knownAgent || got.Calls[0].Week != 0 || got.Calls[0].Total != 0 {
		t.Fatalf("calls = %+v, want one zero row for %s", got.Calls, knownAgent)
	}
}

func TestMCPListGivesNoZeroRowWhileADayIsUnreadable(t *testing.T) {
	desk := deskOf(t, setup{unreadable: []string{"2027-01-01"}}, stdioServer("shared")).used(t, "shared")
	got := listedCalls(t, desk, "shared")
	if len(got.Calls) != 0 {
		t.Fatalf("calls = %+v, want none while a day is unreadable", got.Calls)
	}
	if len(got.Unreadable) != 1 || got.Unreadable[0] != "2027-01-01" {
		t.Fatalf("unreadable days = %v, want 2027-01-01", got.Unreadable)
	}
}

func TestMCPListHidesTheCallsOfAnAgentTheCallerCannotSee(t *testing.T) {
	desk := deskOf(t, setup{hidden: knownAgent, calls: []mcpcalls.Call{
		callOf("mcp__shared__read", knownAgent, time.Hour, 1),
	}}, stdioServer("shared")).used(t, "shared")
	if got := listedCalls(t, desk, "shared"); len(got.Calls) != 0 {
		t.Fatalf("calls = %+v, want none for a hidden agent", got.Calls)
	}
}

func TestMCPListTextNamesTheWeekCallsOfTheServer(t *testing.T) {
	desk := deskOf(t, setup{calls: []mcpcalls.Call{
		callOf("mcp__shared__read", knownAgent, time.Hour, 1),
	}}, stdioServer("shared")).used(t, "shared")
	out, err := desk.run(t, "list", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "1 call this week") {
		t.Fatalf("list text = %q, want the week calls line", out)
	}
}
