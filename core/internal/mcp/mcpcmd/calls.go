package mcpcmd

import (
	"context"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/dayfiles"
	"github.com/Herrscherd/herrscher/core/internal/mcp"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpcalls"
)

type callsReport struct {
	usages     map[string][]mcpcalls.Usage
	unreadable []string
	incomplete bool
	visible    func(agent string) bool
}

func (c commands) callsOf(ctx context.Context, listing mcp.Listing) callsReport {
	visible := func(string) bool { return true }
	if c.Visible != nil {
		visible = func(agent string) bool { return c.Visible(ctx, agent) }
	}
	if c.Calls == nil {
		return callsReport{incomplete: true, visible: visible}
	}
	now := c.now()
	calls, unreadable, err := c.Calls(now.Add(-mcpcalls.Retention), now)
	if err != nil {
		slog.WarnContext(ctx, "the MCP call log could not be read", "err", err)
		return callsReport{incomplete: true, visible: visible}
	}
	names := make([]string, 0, len(listing.Servers))
	for idx := range listing.Servers {
		names = append(names, listing.Servers[idx].Name)
	}
	return callsReport{usages: mcpcalls.UsagesOf(calls, names, now), unreadable: daysOf(unreadable), visible: visible}
}

func daysOf(files []string) []string {
	days := make([]string, 0, len(files))
	for _, file := range files {
		days = append(days, strings.TrimSuffix(file, dayfiles.Ext))
	}
	return days
}

func (c commands) now() time.Time {
	if c.Clock == nil {
		return time.Now()
	}
	return c.Clock()
}

func (r callsReport) rowsOf(server string, agentUse map[string][]string) []mcpcalls.Usage {
	rows := make([]mcpcalls.Usage, 0, len(r.usages[server]))
	for _, usage := range r.usages[server] {
		if r.visible(usage.Agent) {
			rows = append(rows, usage)
		}
	}
	if r.incomplete || len(r.unreadable) > 0 {
		return rows
	}
	for _, agent := range slices.Sorted(maps.Keys(agentUse)) {
		if slices.Contains(agentUse[agent], server) && r.visible(agent) && !hasAgent(rows, agent) {
			rows = append(rows, mcpcalls.Usage{Agent: agent})
		}
	}
	slices.SortFunc(rows, func(first, second mcpcalls.Usage) int { return strings.Compare(first.Agent, second.Agent) })
	return rows
}

func hasAgent(rows []mcpcalls.Usage, agent string) bool {
	return slices.ContainsFunc(rows, func(row mcpcalls.Usage) bool { return row.Agent == agent })
}

func weekCalls(rows []mcpcalls.Usage) int {
	total := 0
	for _, row := range rows {
		total += row.Week
	}
	return total
}
