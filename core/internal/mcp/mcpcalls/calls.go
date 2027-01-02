// Package mcpcalls counts the MCP tool calls a session starts in each turn, in daily files next to the usage ledger, and tallies them per server and agent for mcp list.
package mcpcalls

import (
	"cmp"
	"context"
	"maps"
	"slices"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/dayfiles"
	"github.com/Herrscherd/herrscher/core/mcpname"
)

// Retention is how long a call is kept, the same as the usage ledger.
const Retention = dayfiles.Retention

// Week is the window of the calls a server reports as recent.
const Week = 7 * dayfiles.Day

// Call is the number of calls of one MCP tool a session started in one turn, for the agent that ran it.
type Call struct {
	Time    time.Time `json:"time"`
	Tool    string    `json:"tool"`
	Count   int       `json:"count"`
	Agent   string    `json:"agent,omitempty"`
	Session string    `json:"session"`
	Turn    string    `json:"turn,omitempty"`
}

// Store is the directory of the daily call files.
type Store struct {
	Dir string
	Now func() time.Time
}

type dedupeKey struct {
	session string
	turn    string
	tool    string
}

func (s Store) log() dayfiles.Log[Call, dedupeKey] {
	return dayfiles.Log[Call, dedupeKey]{Dir: s.Dir, Now: s.Now, When: callTime, Key: keyOf}
}

func callTime(call Call) time.Time {
	return call.Time
}

func keyOf(call Call) (dedupeKey, bool) {
	return dedupeKey{session: call.Session, turn: call.Turn, tool: call.Tool}, call.Turn != ""
}

// Record appends the calls to the files of their days. A turn already written for the same session and tool is not written again, so a turn taken up again counts once.
func (s Store) Record(ctx context.Context, calls []Call) error {
	return s.log().Record(ctx, calls)
}

// Calls returns the calls written at since or later, up to now, with the names of the day files that could not be read.
func (s Store) Calls(since, now time.Time) ([]Call, []string, error) {
	return s.log().Read(since, now)
}

// Usage is what one agent called of one server: the calls of the week, the calls kept, and the tool called most in the week, the first by name on a tie, absent when the week has no call.
type Usage struct {
	Agent   string `json:"agent"`
	Week    int    `json:"week"`
	Total   int    `json:"total"`
	TopTool string `json:"top_tool,omitempty"`
}

// UsagesOf tallies the calls of each server among servers, per agent, as they stand at now. A call of a tool no listed server owns, or of a session with no agent, is left out.
func UsagesOf(calls []Call, servers []string, now time.Time) map[string][]Usage {
	tallies := make(map[string]map[string]*tally)
	weekStart := now.Add(-Week)
	for _, call := range calls {
		server, tool, ok := mcpname.Split(call.Tool, servers)
		if !ok || call.Agent == "" {
			continue
		}
		if tallies[server] == nil {
			tallies[server] = make(map[string]*tally)
		}
		if tallies[server][call.Agent] == nil {
			tallies[server][call.Agent] = &tally{weekTools: make(map[string]int)}
		}
		tallies[server][call.Agent].add(call, tool, !call.Time.Before(weekStart))
	}
	out := make(map[string][]Usage, len(tallies))
	for server, byAgent := range tallies {
		out[server] = usagesOfAgents(byAgent)
	}
	return out
}

func usagesOfAgents(byAgent map[string]*tally) []Usage {
	usages := make([]Usage, 0, len(byAgent))
	for _, agent := range slices.Sorted(maps.Keys(byAgent)) {
		usages = append(usages, byAgent[agent].usage(agent))
	}
	return usages
}

type tally struct {
	week      int
	total     int
	weekTools map[string]int
}

func (t *tally) add(call Call, tool string, inWeek bool) {
	t.total += call.Count
	if !inWeek {
		return
	}
	t.week += call.Count
	t.weekTools[tool] += call.Count
}

func (t *tally) usage(agent string) Usage {
	usage := Usage{Agent: agent, Week: t.week, Total: t.total}
	if t.week == 0 {
		return usage
	}
	usage.TopTool = slices.MaxFunc(slices.Sorted(maps.Keys(t.weekTools)), func(first, second string) int {
		return cmp.Compare(t.weekTools[first], t.weekTools[second])
	})
	return usage
}
