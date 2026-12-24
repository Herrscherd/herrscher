package host

import (
	"context"
	"slices"
	"strconv"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/manager"
	"github.com/Herrscherd/herrscher/core/internal/mcp"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpregistry"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpweight"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	paramMCPDeep = "deep"
	paramMCPRole = "role"
	nsMCP        = "mcp"
	verbWeight   = "weight"
)

// MCPWeightDeadline is how long the operator waits for the daemon's mcp weight report: the whole measure budget plus the margin for the servers still stopping.
const MCPWeightDeadline = mcpweight.DefaultBudget + mcpweight.ReplyMargin

type mcpWeightRequest struct {
	agent string
	role  string
	deep  bool
}

func mcpWeightRun(messages *clitext.Messages, lang languageSource, agents agentLookup, measurer *mcpweight.Measurer, store *state.State, keeper *mcpregistry.Keeper) cli.Runner {
	return func(ctx context.Context, in contracts.Input) (contracts.Result, error) {
		req := mcpWeightRequest{agent: in.Get(paramAgent), role: in.Get(paramMCPRole), deep: in.Bool(paramMCPDeep)}
		return mcpWeightReport(ctx, messages, lang(), agents, measurer, store, keeper, req)
	}
}

func mcpWeightReport(ctx context.Context, messages *clitext.Messages, lang i18n.Language, agents agentLookup, measurer *mcpweight.Measurer, store *state.State, keeper *mcpregistry.Keeper, req mcpWeightRequest) (contracts.Result, error) {
	found, ok := agents.Get(req.agent)
	if !ok {
		return contracts.Result{}, &UnknownError{Kind: kindAgent, Name: req.agent}
	}
	declared := mcpregistry.NewCatalog(store, keeper).Inventory(ctx, mcpregistry.Scope{Agent: req.agent})
	selection, err := found.SelectMCPFrom(req.role, provisionedServers(declared))
	if err != nil {
		return contracts.Result{}, localizedMCPProfileError(messages, lang, req.agent, err)
	}
	chosen := chosenBy(selection)
	selected := serversWhere(declared, chosen)
	withheld := serversWhere(declared, func(server mcp.Server) bool { return !chosen(server) })
	results := mcpWeigh(ctx, measurer, selected, req.deep)
	results = append(results, withheldResults(withheld)...)
	return cli.Rendered(results, func(*clitext.Messages, i18n.Language) (string, error) {
		return renderMCPWeight(messages, lang, req.agent, results) + mcpProfileNote(messages, lang, selection), nil
	}), nil
}

func chosenBy(selection agent.MCPSelection) func(mcp.Server) bool {
	return func(server mcp.Server) bool {
		return slices.ContainsFunc(selection.Servers, func(chosen agent.MCPServer) bool { return chosen.Name == server.Name })
	}
}

func serversWhere(declared []mcp.Server, keep func(mcp.Server) bool) []mcp.Server {
	var servers []mcp.Server
	for idx := range declared {
		if keep(declared[idx]) {
			servers = append(servers, declared[idx])
		}
	}
	return servers
}

func localizedMCPProfileError(messages *clitext.Messages, lang i18n.Language, agentName string, err error) error {
	key, params, ok := manager.MaterializeProblem(err, agentName)
	if !ok {
		return err
	}
	text, textErr := messages.Text(i18n.Resolve(lang), key, params)
	if textErr != nil {
		return err
	}
	return localizedHostError{text: text, cause: err}
}

func mcpProfileNote(messages *clitext.Messages, lang i18n.Language, selection agent.MCPSelection) string {
	if selection.Role == "" {
		return ""
	}
	text := messages.For(lang)
	if !selection.Applied {
		return "\n" + text.Text(clitext.ToolWeightNoProfile, clitext.Params{clitext.ParamRole: selection.Role})
	}
	return "\n" + manager.MCPProfileSummary(selection, text.Text)
}

func mcpWeigh(ctx context.Context, measurer *mcpweight.Measurer, servers []mcp.Server, deep bool) []mcpweight.Result {
	if deep {
		return mcpWeighed(measurer.MeasureAll(ctx, servers, mcpweight.DefaultBudget), servers)
	}
	results := make([]mcpweight.Result, 0, len(servers))
	for _, server := range servers {
		results = append(results, mcpweight.Describe(server))
	}
	return mcpWeighed(results, servers)
}

func withheldResults(withheld []mcp.Server) []mcpweight.Result {
	var results []mcpweight.Result
	for _, server := range withheld {
		switch {
		case server.Disabled:
			results = append(results, mcpweight.Withheld(server, mcpweight.CauseDisabled))
		case server.Unused:
			results = append(results, mcpweight.Withheld(server, mcpweight.CauseUnused))
		}
	}
	return results
}

func mcpWeighed(results []mcpweight.Result, servers []mcp.Server) []mcpweight.Result {
	envs := make(map[string]map[string]string, len(servers))
	for idx := range servers {
		envs[servers[idx].Name] = servers[idx].Env
	}
	for idx := range results {
		results[idx].Stderr = stderrTail(results[idx].Stderr, envs[results[idx].Name])
	}
	return results
}

func renderMCPWeight(messages *clitext.Messages, lang i18n.Language, agentName string, results []mcpweight.Result) string {
	text := messages.For(lang)
	if len(results) == 0 {
		return text.Text(clitext.ToolWeightNone, nil)
	}
	var body strings.Builder
	_, _ = body.WriteString(text.Text(clitext.ToolWeightHeader, clitext.Params{clitext.ParamAgent: agentName}) + "\n")
	for index := range results {
		_, _ = body.WriteString(mcpWeightLine(text, results[index]) + "\n")
	}
	_, _ = body.WriteString(mcpWeightTotal(text, results) + "\n")
	_, _ = body.WriteString(text.Text(clitext.ToolWeightEstimate, nil))
	return body.String()
}

func mcpWeightTotal(text *clitext.Translator, results []mcpweight.Result) string {
	var total mcpWeightSum
	for index := range results {
		if results[index].Measured {
			total.tools += results[index].Tools
			total.bytes += results[index].Bytes
			total.tokens += results[index].Tokens
		}
	}
	return text.Text(clitext.ToolWeightTotal, clitext.Params{
		clitext.ParamTools:  total.tools,
		clitext.ParamBytes:  total.bytes,
		clitext.ParamTokens: total.tokens,
	})
}

func mcpWeightLine(text *clitext.Translator, result mcpweight.Result) string {
	if result.Measured {
		return mcpMeasuredLine(text, result)
	}
	if result.Cause == mcpweight.CauseDisabled || result.Cause == mcpweight.CauseUnused {
		return mcpWithheldLine(text, result)
	}
	line := text.Text(clitext.ToolWeightFailed, clitext.Params{
		clitext.ParamName:      result.Name,
		clitext.ParamTransport: result.Transport,
	}) + clitext.DetailOf(text, text.Text(mcpWeightCauseKey(result.Cause), nil))
	return withServerStderr(text, line, result.Stderr)
}

func mcpWithheldLine(text *clitext.Translator, result mcpweight.Result) string {
	line := text.Text(clitext.ToolWeightWithheld, clitext.Params{
		clitext.ParamName:      result.Name,
		clitext.ParamTransport: result.Transport,
	})
	return line + clitext.DetailOf(text, text.Text(mcpWeightCauseKey(result.Cause), nil))
}

func mcpMeasuredLine(text *clitext.Translator, result mcpweight.Result) string {
	line := text.Text(clitext.ToolWeightMeasured, clitext.Params{
		clitext.ParamName:      result.Name,
		clitext.ParamTransport: result.Transport,
		clitext.ParamTools:     result.Tools,
		clitext.ParamBytes:     result.Bytes,
		clitext.ParamTokens:    result.Tokens,
	})
	if result.Cause == "" {
		return line
	}
	stopped := text.Text(clitext.ToolWeightStopped, clitext.Params{
		clitext.ParamName: result.Name,
	}) + clitext.DetailOf(text, text.Text(mcpWeightCauseKey(result.Cause), nil))
	return withServerStderr(text, line+"\n"+stopped, result.Stderr)
}

func withServerStderr(text *clitext.Translator, line, stderr string) string {
	if stderr == "" {
		return line
	}
	return line + "\n" + text.Text(clitext.ToolWeightStderr, clitext.Params{clitext.ParamStderr: strconv.Quote(stderr)})
}

func mcpWeightCauseKey(cause mcpweight.Cause) clitext.Key {
	switch cause {
	case mcpweight.CauseNotStdio:
		return clitext.ToolWeightCauseNotStdio
	case mcpweight.CauseNotStarted:
		return clitext.ToolWeightCauseNotStarted
	case mcpweight.CauseStart:
		return clitext.ToolWeightCauseStart
	case mcpweight.CauseExited:
		return clitext.ToolWeightCauseExited
	case mcpweight.CauseTimeout:
		return clitext.ToolWeightCauseTimeout
	case mcpweight.CauseBudget:
		return clitext.ToolWeightCauseBudget
	case mcpweight.CauseCanceled:
		return clitext.ToolWeightCauseCanceled
	case mcpweight.CauseRejected:
		return clitext.ToolWeightCauseRejected
	case mcpweight.CauseTooLarge:
		return clitext.ToolWeightCauseTooLarge
	case mcpweight.CauseTooManyPages:
		return clitext.ToolWeightCauseTooMany
	case mcpweight.CauseStop:
		return clitext.ToolWeightCauseStop
	case mcpweight.CauseProtocol:
		return clitext.ToolWeightCauseProtocol
	case mcpweight.CauseDisabled:
		return clitext.ToolWeightCauseDisabled
	case mcpweight.CauseUnused:
		return clitext.ToolWeightCauseUnused
	}
	return clitext.ToolWeightCauseProtocol
}
