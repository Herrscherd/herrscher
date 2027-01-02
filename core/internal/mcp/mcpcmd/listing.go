package mcpcmd

import (
	"maps"
	"slices"
	"strings"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/mcp"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpcalls"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpregistry"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpweight"
)

type listEntry struct {
	mcp.Record

	DefaultUse      bool             `json:"default_use"`
	Loading         string           `json:"loading"`
	Calls           []mcpcalls.Usage `json:"calls"`
	CallsUnreadable []string         `json:"calls_unreadable_days,omitempty"`
}

func entriesOf(listing mcp.Listing, report callsReport) []listEntry {
	var entries []listEntry
	for idx := range listing.Servers {
		name := listing.Servers[idx].Name
		entries = append(entries, listEntry{
			Record:          listing.Servers[idx],
			DefaultUse:      slices.Contains(listing.Defaults, name),
			Loading:         string(loadingOf(listing.AlwaysLoad, name)),
			Calls:           report.rowsOf(name, listing.AgentUse),
			CallsUnreadable: report.unreadable,
		})
	}
	return entries
}

func loadingOf(always []string, name string) mcp.Loading {
	if slices.Contains(always, name) {
		return mcp.LoadAlways
	}
	return mcp.LoadOnDemand
}

func listingText(text *clitext.Translator, listing mcp.Listing, report callsReport) string {
	servers := listing.Servers
	if len(servers) == 0 {
		return text.Text(clitext.MCPListNone, nil)
	}
	var body strings.Builder
	for idx := range servers {
		writeServer(&body, text, servers[idx], listing, report)
	}
	if len(report.unreadable) > 0 {
		_, _ = body.WriteString(text.Text(clitext.MCPListCallsUnreadable, clitext.Params{clitext.ParamDates: strings.Join(report.unreadable, ", ")}) + "\n")
	}
	_, _ = body.WriteString(weightTotals(text, servers, listing.AgentUse, listing.Defaults))
	return strings.TrimSuffix(body.String(), "\n")
}

func writeServer(body *strings.Builder, text *clitext.Translator, server mcp.Record, listing mcp.Listing, report callsReport) {
	agentUses, defaults := listing.AgentUse, listing.Defaults
	_, _ = body.WriteString(text.Text(clitext.MCPListLine, clitext.Params{
		clitext.ParamName:      server.Name,
		clitext.ParamTransport: server.Transport,
		clitext.ParamStatus:    statusText(text, server.Status),
	}) + "\n")
	_, _ = body.WriteString(text.Text(clitext.MCPListTarget, clitext.Params{clitext.ParamTarget: targetText(server)}) + "\n")
	_, _ = body.WriteString(originLine(text, server.Origin) + "\n")
	_, _ = body.WriteString(weightLine(text, server) + "\n")
	for _, tool := range slices.Sorted(maps.Keys(server.ToolRules)) {
		_, _ = body.WriteString(text.Text(clitext.MCPToolRuleLine, clitext.Params{
			clitext.ParamTool: tool,
			clitext.ParamRule: ruleText(text, server.ToolRules[tool]),
		}) + "\n")
	}
	if server.Weight == nil && len(server.ToolRules) > 0 {
		_, _ = body.WriteString(text.Text(clitext.MCPListRulesUnchecked, nil) + "\n")
	}
	if agents := agentsUsing(agentUses, server.Name); len(agents) > 0 {
		_, _ = body.WriteString(text.Text(clitext.MCPListAgents, clitext.Params{clitext.ParamAgents: strings.Join(agents, ", ")}) + "\n")
	}
	if slices.Contains(defaults, server.Name) {
		_, _ = body.WriteString(text.Text(clitext.MCPListDefault, nil) + "\n")
	}
	if loadingOf(listing.AlwaysLoad, server.Name) == mcp.LoadAlways {
		_, _ = body.WriteString(text.Text(clitext.MCPListAlways, nil) + "\n")
	}
	if week := weekCalls(report.rowsOf(server.Name, agentUses)); week > 0 {
		_, _ = body.WriteString(text.Text(clitext.MCPListCalls, clitext.Params{clitext.ParamCount: week}) + "\n")
	}
	if len(server.EnvKeys) > 0 {
		_, _ = body.WriteString(text.Text(clitext.MCPListEnv, clitext.Params{clitext.ParamNames: strings.Join(server.EnvKeys, ", ")}) + "\n")
	}
	if line := causeText(text, server); line != "" {
		_, _ = body.WriteString(line + "\n")
	}
	if server.Journal != "" {
		_, _ = body.WriteString(text.Text(clitext.MCPListJournal, clitext.Params{clitext.ParamStderr: server.Journal}) + "\n")
	}
}

func causeText(text *clitext.Translator, server mcp.Record) string {
	switch {
	case server.Status == mcp.StatusPending && server.Cause == mcpregistry.CauseOAuthExpired:
		return text.Text(clitext.MCPErrOAuthExpired, clitext.Params{clitext.ParamName: server.Name})
	case server.Status == mcp.StatusFailed && server.Cause == mcpregistry.CauseOAuthUnavailable:
		return text.Text(clitext.MCPErrOAuthUnavailable, clitext.Params{clitext.ParamName: server.Name})
	case server.Status == mcp.StatusFailed:
		return text.Text(clitext.MCPListCause, nil) + clitext.DetailOf(text, text.Text(weightCauseKey(mcpweight.Cause(server.Cause)), nil))
	}
	return ""
}

func ruleText(text *clitext.Translator, rule mcp.ToolRule) string {
	switch rule {
	case mcp.ToolAuto:
		return text.Text(clitext.MCPRuleAuto, nil)
	case mcp.ToolAsk:
		return text.Text(clitext.MCPRuleAsk, nil)
	case mcp.ToolNever:
		return text.Text(clitext.MCPRuleNever, nil)
	}
	return string(rule)
}

type weightSum struct {
	tools, bytes, tokens, unmeasured int
}

func weightTotals(text *clitext.Translator, servers []mcp.Record, agentUses map[string][]string, defaults []string) string {
	byName := make(map[string]mcp.Record, len(servers))
	for i := range servers {
		byName[servers[i].Name] = servers[i]
	}
	var body strings.Builder
	for _, agentName := range slices.Sorted(maps.Keys(agentUses)) {
		if len(agentUses[agentName]) == 0 {
			continue
		}
		sum := sumWeights(agentUses[agentName], byName)
		_, _ = body.WriteString(text.Text(clitext.MCPListAgentWeight, clitext.Params{
			clitext.ParamAgent:  agentName,
			clitext.ParamTools:  sum.tools,
			clitext.ParamBytes:  sum.bytes,
			clitext.ParamTokens: sum.tokens,
		}) + "\n")
		_, _ = body.WriteString(unmeasuredLine(text, sum))
	}
	if len(defaults) > 0 {
		sum := sumWeights(defaults, byName)
		_, _ = body.WriteString(text.Text(clitext.MCPListDefaultWeight, clitext.Params{
			clitext.ParamTools:  sum.tools,
			clitext.ParamBytes:  sum.bytes,
			clitext.ParamTokens: sum.tokens,
		}) + "\n")
		_, _ = body.WriteString(unmeasuredLine(text, sum))
	}
	return body.String()
}

func sumWeights(set []string, byName map[string]mcp.Record) weightSum {
	var sum weightSum
	for _, name := range set {
		server, ok := byName[name]
		if !ok || server.Status == mcp.StatusDisabled {
			continue
		}
		if server.Weight == nil {
			sum.unmeasured++
			continue
		}
		sum.tools += server.Weight.Tools
		sum.bytes += server.Weight.Bytes
		sum.tokens += server.Weight.Tokens
	}
	return sum
}

func unmeasuredLine(text *clitext.Translator, sum weightSum) string {
	if sum.unmeasured == 0 {
		return ""
	}
	return text.Text(clitext.MCPListUnmeasured, clitext.Params{clitext.ParamCount: sum.unmeasured}) + "\n"
}

func weightLine(text *clitext.Translator, server mcp.Record) string {
	if server.Weight == nil {
		return text.Text(clitext.MCPListWeightNone, nil)
	}
	return text.Text(clitext.MCPListWeight, clitext.Params{
		clitext.ParamTools:  server.Weight.Tools,
		clitext.ParamBytes:  server.Weight.Bytes,
		clitext.ParamTokens: server.Weight.Tokens,
	})
}

func agentsUsing(agentUses map[string][]string, server string) []string {
	var agents []string
	for _, agentName := range slices.Sorted(maps.Keys(agentUses)) {
		if slices.Contains(agentUses[agentName], server) {
			agents = append(agents, agentName)
		}
	}
	return agents
}

func targetText(server mcp.Record) string {
	if server.Command == "" {
		return server.URL
	}
	return strings.Join(append([]string{server.Command}, server.Args...), " ")
}

func originLine(text *clitext.Translator, origin string) string {
	if origin == "" {
		return text.Text(clitext.MCPListOriginAdded, nil)
	}
	return text.Text(clitext.MCPListOriginImported, clitext.Params{clitext.ParamFrom: origin})
}

func statusText(text *clitext.Translator, status mcp.Status) string {
	keys := map[mcp.Status]clitext.Key{
		mcp.StatusPending:   clitext.MCPStatusPending,
		mcp.StatusConnected: clitext.AccountStateConnected,
		mcp.StatusFailed:    clitext.MCPStatusFailed,
		mcp.StatusDisabled:  clitext.MCPStatusDisabled,
	}
	return text.Text(keys[status], nil)
}
