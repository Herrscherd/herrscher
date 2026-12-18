package host

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/manager"
	"github.com/Herrscherd/herrscher/core/internal/mcpregistry"
	"github.com/Herrscherd/herrscher/core/internal/mcpweight"
	"github.com/Herrscherd/herrscher/core/internal/oauthflow"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/localized"
)

const (
	verbMCPAdd      = "add"
	verbMCPList     = "list"
	verbMCPRemove   = "remove"
	verbMCPRestart  = "restart"
	verbMCPImport   = "import"
	verbMCPEnable   = "enable"
	verbMCPDisable  = "disable"
	verbMCPRule     = "rule"
	paramMCPCmd     = "command"
	paramMCPArgs    = "args"
	paramMCPURL     = "url"
	paramMCPTrans   = "transport"
	paramMCPEnv     = "env"
	paramMCPFrom    = "from"
	paramMCPTrust   = "trust-tracked"
	paramMCPDefault = "default"
	paramMCPTool    = "tool"
	paramMCPRule    = "rule"
	mcpRedacted     = "***"
	mcpMinSecret    = 4
	mcpImportLimit  = 1 << 20
	mcpStderrBytes  = 1 << 10
	transportStdio  = "stdio"
	transportHTTP   = "http"
	transportSSE    = "sse"
	transportURL    = "url"
	mcpOriginAdded  = ""
	mcpArgSeparator = " "
)

type mcpTransportError struct {
	Transport string
}

func (e *mcpTransportError) Error() string {
	return fmt.Sprintf("mcp: transport %q is not supported", e.Transport)
}

type mcpImportTrackedError struct {
	From string
}

func (e *mcpImportTrackedError) Error() string {
	return fmt.Sprintf("mcp import: %s is tracked by git, read it and run the import again with --trust-tracked", e.From)
}

func (e *mcpImportTrackedError) Notice() contracts.Notice {
	return contracts.Notice{Code: contracts.CodeMCPImportTracked, Args: []contracts.Arg{contracts.Text("From", e.From)}}
}

type mcpProbe func(context.Context, agent.MCPServer) mcpweight.Result

type mcpRefresher interface {
	ChangeMCPUse(ctx context.Context, change func() error) error
}

type mcpRegistry struct {
	cliMessages *clitext.Messages
	lang        languageSource
	store       *state.State
	probe       mcpProbe
	agents      agentLookup
	refresher   mcpRefresher
	keeper      *mcpregistry.Keeper
	signIn      *oauthflow.Gate
	signIns     *signInWaits
	linkTo      func(string)
}

func mcpRegistryVerbs(cliMessages *clitext.Messages, lang languageSource, store *state.State, probe mcpProbe, agents agentLookup, refresher mcpRefresher, keeper *mcpregistry.Keeper, signIns *signInWaits) ([]contracts.Cmd, error) {
	registry := mcpRegistry{cliMessages: cliMessages, lang: lang, store: store, probe: probe, agents: agents, refresher: refresher, keeper: keeper, signIn: new(oauthflow.Gate), signIns: signIns}
	registry.linkTo = registry.printLink
	var decls cli.Declared
	decls.Add(registry.addVerb())
	decls.Add(registry.listVerb())
	decls.Add(registry.removeVerb())
	decls.Add(registry.restartVerb())
	decls.Add(registry.importVerb())
	decls.Add(registry.toggleVerb(verbMCPEnable, clitext.CmdHelpMCPEnable, false))
	decls.Add(registry.toggleVerb(verbMCPDisable, clitext.CmdHelpMCPDisable, true))
	decls.Add(registry.ruleVerb())
	decls.Add(registry.connectVerb())
	return decls.Result()
}

func (r mcpRegistry) addVerb() (contracts.Cmd, error) {
	return contracts.New(nsMCP, verbMCPAdd).Access(nsMCP, contracts.LevelAdmin).
		Help(clitext.CmdHelpMCPAdd).
		ValueParam(paramName, clitext.CmdParamMCPName, false).
		ValueParam(paramMCPCmd, clitext.CmdParamMCPCommand, false).
		ValueParam(paramMCPArgs, clitext.CmdParamMCPArgs, false).
		ValueParam(paramMCPURL, clitext.CmdParamMCPURL, false).
		ValueParam(paramMCPTrans, clitext.CmdParamMCPTransport, false).
		ValueParam(paramMCPEnv, clitext.CmdParamMCPEnv, false).
		Do(func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
			return cli.Data(r.add(ctx, input))
		})
}

func (r mcpRegistry) listVerb() (contracts.Cmd, error) {
	return contracts.New(nsMCP, verbMCPList).
		Help(clitext.CmdHelpMCPList).
		Reads().
		Do(func(_ context.Context, input contracts.Input) (contracts.Result, error) {
			if input.JSON {
				return jsonDataResult(r.listEntries())
			}
			return cli.Data(r.list(), nil)
		})
}

type mcpListEntry struct {
	state.MCPServer

	DefaultUse bool `json:"default_use"`
}

func (r mcpRegistry) listEntries() []mcpListEntry {
	_, defaults := r.store.MCPUseSnapshot()
	var entries []mcpListEntry
	servers := r.store.SnapshotMCPServers()
	for idx := range servers {
		entries = append(entries, mcpListEntry{MCPServer: servers[idx], DefaultUse: slices.Contains(defaults, servers[idx].Name)})
	}
	return entries
}

func (r mcpRegistry) removeVerb() (contracts.Cmd, error) {
	return contracts.New(nsMCP, verbMCPRemove).Access(nsMCP, contracts.LevelAdmin).
		Help(clitext.CmdHelpMCPRemove).
		ValueParam(paramName, clitext.CmdParamMCPName, false).
		Do(func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
			return cli.Data(r.remove(ctx, input))
		})
}

func (r mcpRegistry) restartVerb() (contracts.Cmd, error) {
	return contracts.New(nsMCP, verbMCPRestart).Bound(mcpRestartLimit).Access(nsMCP, contracts.LevelAdmin).
		Help(clitext.CmdHelpMCPRestart).
		ValueParam(paramName, clitext.CmdParamMCPName, false).
		Do(func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
			ctx, cancel := context.WithTimeout(ctx, mcpRestartLimit)
			defer cancel()
			return cli.Data(r.restart(ctx, input))
		})
}

func (r mcpRegistry) importVerb() (contracts.Cmd, error) {
	return contracts.New(nsMCP, verbMCPImport).Access(nsMCP, contracts.LevelAdmin).
		Help(clitext.CmdHelpMCPImport).
		ValueParam(paramMCPFrom, clitext.CmdParamMCPFrom, true).
		Param(paramMCPTrust, clitext.CmdParamMCPTrust, false).
		Do(func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
			return cli.Data(r.importFile(ctx, input))
		})
}

func (r mcpRegistry) toggleVerb(verb, help string, disabled bool) (contracts.Cmd, error) {
	return contracts.New(nsMCP, verb).Bound(manager.MCPOperationTimeout).Access(nsMCP, contracts.LevelAdmin).
		Help(help).
		ValueParam(paramName, clitext.CmdParamMCPName, false).
		ValueParam(paramAgent, clitext.CmdParamMCPAgent, false).
		ValueParam(paramSession, clitext.CmdParamMCPSession, false).
		Param(paramMCPDefault, clitext.CmdParamMCPDefault, false).
		Do(func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
			return cli.Data(r.toggle(ctx, input, disabled))
		})
}

func (r mcpRegistry) ruleVerb() (contracts.Cmd, error) {
	return contracts.New(nsMCP, verbMCPRule).Access(nsMCP, contracts.LevelAdmin).
		Help(clitext.CmdHelpMCPRule).
		ValueParam(paramName, clitext.CmdParamMCPName, false).
		ValueParam(paramMCPTool, clitext.CmdParamMCPTool, false).
		ValueParam(paramMCPRule, clitext.CmdParamMCPRule, false).
		Do(func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
			return cli.Data(r.rule(ctx, input))
		})
}

func (r mcpRegistry) rule(_ context.Context, input contracts.Input) (string, error) {
	name := mcpNameOf(input)
	if name == "" {
		return "", r.fail(nil, clitext.MCPErrNoName, nil)
	}
	tool := strings.TrimSpace(input.Get(paramMCPTool))
	if tool == "" {
		return "", r.fail(nil, clitext.MCPErrNoTool, nil)
	}
	if !state.ValidMCPToolName(tool) {
		return "", r.fail(state.ErrInvalidMCPTool, clitext.MCPErrTool, clitext.Params{clitext.ParamTool: tool})
	}
	raw := strings.TrimSpace(input.Get(paramMCPRule))
	rule, ok := state.ParseMCPToolRule(raw)
	if !ok {
		return "", r.fail(state.ErrInvalidMCPToolRule, clitext.MCPErrToolRule, clitext.Params{clitext.ParamRule: raw, clitext.ParamChoices: clitext.Choices(mcpToolRuleNames())})
	}
	server, err := r.store.SetMCPToolRule(name, tool, rule)
	if err != nil {
		if errors.Is(err, state.ErrUnknownMCPServer) {
			return "", r.unknown(name)
		}
		return "", err
	}
	text := r.text()
	reply := text.Text(clitext.MCPToolRuleSet, clitext.Params{clitext.ParamName: name, clitext.ParamTool: tool, clitext.ParamRule: string(rule)})
	switch {
	case toolNotExposed(server, tool):
		reply += "\n" + text.Text(clitext.MCPToolRuleUndeclared, clitext.Params{clitext.ParamName: name, clitext.ParamTool: tool})
	case server.Weight == nil:
		reply += "\n" + text.Text(clitext.MCPToolRuleUnverified, clitext.Params{clitext.ParamName: name, clitext.ParamTool: tool})
	}
	return reply, nil
}

func toolNotExposed(server state.MCPServer, tool string) bool {
	return server.Weight != nil && len(server.Weight.ToolNames) > 0 && !slices.Contains(server.Weight.ToolNames, tool)
}

func (r mcpRegistry) text() *clitext.Translator {
	return replyText(r.cliMessages, r.lang())
}

func (r mcpRegistry) fail(cause error, key clitext.Key, params clitext.Params) error {
	return r.cliMessages.Failure(i18n.Resolve(r.lang()), cause, key, params)
}

type mcpBatch struct {
	records []state.MCPServer
	envs    map[string]map[string]string
}

func (r mcpRegistry) add(ctx context.Context, input contracts.Input) (string, error) {
	name := mcpNameOf(input)
	if name == "" {
		return "", r.fail(nil, clitext.MCPErrNoName, nil)
	}
	if !agent.ValidMCPName(name) {
		return "", r.fail(&agent.InvalidMCPNameError{Name: name}, clitext.MCPErrName, clitext.Params{clitext.ParamName: name})
	}
	record, env, err := r.recordFromInput(name, input)
	if err != nil {
		return "", err
	}
	batch := mcpBatch{records: []state.MCPServer{record}, envs: map[string]map[string]string{name: env}}
	if err := r.persist(ctx, batch); err != nil {
		return "", err
	}
	return r.text().Text(clitext.MCPAdded, clitext.Params{clitext.ParamName: name}), nil
}

func (r mcpRegistry) persist(ctx context.Context, batch mcpBatch) error {
	if err := r.checkAbsent(batch.records); err != nil {
		return err
	}
	for idx := range batch.records {
		name := batch.records[idx].Name
		if err := r.storeEnv(ctx, name, batch.envs[name]); err != nil {
			return errors.Join(err, r.forgetBatch(ctx, batch))
		}
	}
	if err := r.store.AddMCPServers(batch.records); err != nil {
		return errors.Join(r.duplicate(err, firstDuplicate(r.store, batch.records)), r.forgetBatch(ctx, batch))
	}
	return nil
}

func (r mcpRegistry) checkAbsent(records []state.MCPServer) error {
	if name := firstDuplicate(r.store, records); name != "" {
		return r.fail(state.ErrMCPServerExists, clitext.MCPErrExists, clitext.Params{clitext.ParamName: name})
	}
	return nil
}

func (r mcpRegistry) forgetBatch(ctx context.Context, batch mcpBatch) error {
	var errs []error
	for idx := range batch.records {
		name := batch.records[idx].Name
		errs = append(errs, mcpregistry.Forget(ctx, r.keeper.Dir, name, slices.Sorted(maps.Keys(batch.envs[name]))))
	}
	return errors.Join(errs...)
}

func (r mcpRegistry) recordFromInput(name string, input contracts.Input) (state.MCPServer, map[string]string, error) {
	command := strings.TrimSpace(input.Get(paramMCPCmd))
	url := strings.TrimSpace(input.Get(paramMCPURL))
	transport, err := mcpTransportOf(input.Get(paramMCPTrans), command, url)
	if err != nil {
		return state.MCPServer{}, nil, r.transportFailure(err)
	}
	if !targetMatches(transport, command, url) {
		return state.MCPServer{}, nil, r.fail(nil, clitext.MCPErrTarget, nil)
	}
	args, ok := parseMCPArgs(input.Get(paramMCPArgs))
	if !ok {
		return state.MCPServer{}, nil, r.fail(nil, clitext.MCPErrArgs, nil)
	}
	env, err := parseMCPEnv(name, input.Get(paramMCPEnv))
	if _, syntax := errors.AsType[*mcpEnvSyntaxError](err); syntax {
		return state.MCPServer{}, nil, r.envPayloadFailure(err)
	}
	if err != nil {
		return state.MCPServer{}, nil, r.envFailure(err)
	}
	if err := r.checkEnvValues(name, env); err != nil {
		return state.MCPServer{}, nil, err
	}
	record := state.MCPServer{Name: name, Transport: transport, Command: command, Args: args, URL: url, EnvKeys: slices.Sorted(maps.Keys(env)), Status: state.MCPPending}
	return record, env, nil
}

func (r mcpRegistry) checkEnvValues(server string, env map[string]string) error {
	for _, key := range slices.Sorted(maps.Keys(env)) {
		params := clitext.Params{clitext.ParamServer: server, clitext.ParamKey: key}
		if strings.ContainsAny(env[key], "\r\n") {
			return r.fail(nil, clitext.MCPErrEnvValueNewline, params)
		}
		if strings.ContainsRune(env[key], 0) {
			return r.fail(nil, clitext.MCPErrEnvValueNUL, params)
		}
		if len(env[key]) < mcpMinSecret {
			return r.fail(nil, clitext.MCPErrEnvShort, params)
		}
	}
	return nil
}

func (r mcpRegistry) envPayloadFailure(err error) error {
	redacted := agent.RedactJSONError(err)
	key, params, _ := manager.PayloadProblem(redacted)
	return r.fail(redacted, key, params)
}

func (r mcpRegistry) envFailure(err error) error {
	var keyErr *agent.InvalidMCPEnvKeyError
	if !errors.As(err, &keyErr) {
		return err
	}
	params := clitext.Params{clitext.ParamServer: keyErr.Server, clitext.ParamKey: keyErr.Key}
	keys := map[agent.MCPEnvKeyReason]clitext.Key{
		agent.MCPEnvKeyEmpty:   clitext.MCPErrEnvEmpty,
		agent.MCPEnvKeyEquals:  clitext.MCPErrEnvEquals,
		agent.MCPEnvKeyNUL:     clitext.MCPErrEnvNUL,
		agent.MCPEnvKeyNewline: clitext.MCPErrEnvNewline,
		agent.MCPEnvKeyVault:   clitext.MCPErrEnvVault,
	}
	return r.fail(err, keys[keyErr.Reason], params)
}

func (r mcpRegistry) storeEnv(ctx context.Context, server string, env map[string]string) error {
	if err := mcpregistry.Store(ctx, r.keeper.Dir, server, env); err != nil {
		return r.fail(err, clitext.MCPErrVault, nil)
	}
	return nil
}

func (r mcpRegistry) vaultFailure(err error) error {
	if missing, ok := errors.AsType[*agent.MissingMCPEnvError](err); ok {
		return r.fail(err, clitext.MCPErrEnvMissing, clitext.Params{clitext.ParamServer: missing.Server, clitext.ParamKey: missing.Key})
	}
	return r.fail(err, clitext.MCPErrVault, nil)
}

func (r mcpRegistry) duplicate(err error, name string) error {
	if errors.Is(err, state.ErrMCPServerExists) {
		return r.fail(err, clitext.MCPErrExists, clitext.Params{clitext.ParamName: name})
	}
	return err
}

func (r mcpRegistry) transportFailure(err error) error {
	var transportErr *mcpTransportError
	if errors.As(err, &transportErr) {
		return r.fail(err, clitext.MCPErrTransport, clitext.Params{clitext.ParamTransport: transportErr.Transport, clitext.ParamChoices: clitext.Choices(mcpTransports())})
	}
	return err
}

func (r mcpRegistry) list() string {
	text := r.text()
	servers := r.store.SnapshotMCPServers()
	if len(servers) == 0 {
		return text.Text(clitext.MCPListNone, nil)
	}
	agentUses, defaults := r.store.MCPUseSnapshot()
	var body strings.Builder
	for idx := range servers {
		r.writeServerLines(&body, text, servers[idx], agentUses, defaults)
	}
	_, _ = body.WriteString(r.weightTotals(text, servers, agentUses, defaults))
	return strings.TrimSuffix(body.String(), "\n")
}

func (r mcpRegistry) writeServerLines(body *strings.Builder, text *clitext.Translator, server state.MCPServer, agentUses map[string][]string, defaults []string) {
	_, _ = body.WriteString(text.Text(clitext.MCPListLine, clitext.Params{
		clitext.ParamName:      server.Name,
		clitext.ParamTransport: server.Transport,
		clitext.ParamStatus:    r.statusText(server.Status),
	}) + "\n")
	_, _ = body.WriteString(text.Text(clitext.MCPListTarget, clitext.Params{clitext.ParamTarget: mcpTargetOf(server)}) + "\n")
	_, _ = body.WriteString(r.originLine(text, server.Origin) + "\n")
	_, _ = body.WriteString(r.weightLine(text, server) + "\n")
	for _, tool := range slices.Sorted(maps.Keys(server.ToolRules)) {
		_, _ = body.WriteString(text.Text(clitext.MCPToolRuleLine, clitext.Params{
			clitext.ParamTool: tool,
			clitext.ParamRule: mcpRuleText(text, server.ToolRules[tool]),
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

func causeText(text *clitext.Translator, server state.MCPServer) string {
	switch {
	case server.Status == state.MCPPending && server.Cause == mcpregistry.CauseOAuthExpired:
		return text.Text(clitext.MCPErrOAuthExpired, clitext.Params{clitext.ParamName: server.Name})
	case server.Status == state.MCPFailed && server.Cause == mcpregistry.CauseOAuthUnavailable:
		return text.Text(clitext.MCPErrOAuthUnavailable, clitext.Params{clitext.ParamName: server.Name})
	case server.Status == state.MCPFailed:
		return text.Text(clitext.MCPListCause, nil) + clitext.DetailOf(text, text.Text(mcpWeightCauseKey(mcpweight.Cause(server.Cause)), nil))
	}
	return ""
}

func mcpRuleText(text *clitext.Translator, rule state.MCPToolRule) string {
	switch rule {
	case state.MCPToolAuto:
		return text.Text(clitext.MCPRuleAuto, nil)
	case state.MCPToolAsk:
		return text.Text(clitext.MCPRuleAsk, nil)
	case state.MCPToolNever:
		return text.Text(clitext.MCPRuleNever, nil)
	}
	return string(rule)
}

type mcpWeightSum struct {
	tools, bytes, tokens, unmeasured int
}

func (r mcpRegistry) weightTotals(text *clitext.Translator, servers []state.MCPServer, agentUses map[string][]string, defaults []string) string {
	byName := make(map[string]state.MCPServer, len(servers))
	for i := range servers {
		byName[servers[i].Name] = servers[i]
	}
	var body strings.Builder
	for _, agentName := range slices.Sorted(maps.Keys(agentUses)) {
		if len(agentUses[agentName]) == 0 {
			continue
		}
		sum := sumMCPWeights(agentUses[agentName], byName)
		_, _ = body.WriteString(text.Text(clitext.MCPListAgentWeight, clitext.Params{
			clitext.ParamAgent:  agentName,
			clitext.ParamTools:  sum.tools,
			clitext.ParamBytes:  sum.bytes,
			clitext.ParamTokens: sum.tokens,
		}) + "\n")
		_, _ = body.WriteString(unmeasuredLine(text, sum))
	}
	if len(defaults) > 0 {
		sum := sumMCPWeights(defaults, byName)
		_, _ = body.WriteString(text.Text(clitext.MCPListDefaultWeight, clitext.Params{
			clitext.ParamTools:  sum.tools,
			clitext.ParamBytes:  sum.bytes,
			clitext.ParamTokens: sum.tokens,
		}) + "\n")
		_, _ = body.WriteString(unmeasuredLine(text, sum))
	}
	return body.String()
}

func sumMCPWeights(set []string, byName map[string]state.MCPServer) mcpWeightSum {
	var sum mcpWeightSum
	for _, name := range set {
		server, ok := byName[name]
		if !ok || server.Status == state.MCPDisabled {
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

func unmeasuredLine(text *clitext.Translator, sum mcpWeightSum) string {
	if sum.unmeasured == 0 {
		return ""
	}
	return text.Text(clitext.MCPListUnmeasured, clitext.Params{clitext.ParamCount: sum.unmeasured}) + "\n"
}

func (r mcpRegistry) weightLine(text *clitext.Translator, server state.MCPServer) string {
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

func mcpTargetOf(server state.MCPServer) string {
	if server.Command == "" {
		return server.URL
	}
	return strings.Join(append([]string{server.Command}, server.Args...), mcpArgSeparator)
}

func (r mcpRegistry) originLine(text *clitext.Translator, origin string) string {
	if origin == mcpOriginAdded {
		return text.Text(clitext.MCPListOriginAdded, nil)
	}
	return text.Text(clitext.MCPListOriginImported, clitext.Params{clitext.ParamFrom: origin})
}

func (r mcpRegistry) statusText(status state.MCPStatus) string {
	keys := map[state.MCPStatus]clitext.Key{
		state.MCPPending:   clitext.MCPStatusPending,
		state.MCPConnected: clitext.AccountStateConnected,
		state.MCPFailed:    clitext.MCPStatusFailed,
		state.MCPDisabled:  clitext.MCPStatusDisabled,
	}
	return r.text().Text(keys[status], nil)
}

func (r mcpRegistry) remove(ctx context.Context, input contracts.Input) (string, error) {
	name := mcpNameOf(input)
	if name == "" {
		return "", r.fail(nil, clitext.MCPErrNoName, nil)
	}
	if !agent.ValidMCPName(name) {
		return "", r.fail(&agent.InvalidMCPNameError{Name: name}, clitext.MCPErrName, clitext.Params{clitext.ParamName: name})
	}
	_, registered := r.store.FindMCPServer(name)
	if registered {
		if _, err := r.store.RemoveMCPServer(name); err != nil {
			return "", err
		}
	}
	erased, err := mcpregistry.ForgetServer(ctx, r.keeper.Dir, name)
	if err != nil {
		return "", r.fail(err, clitext.MCPErrForget, clitext.Params{clitext.ParamName: name})
	}
	if !registered && erased == 0 {
		return "", r.unknown(name)
	}
	return r.text().Text(clitext.MCPRemoved, clitext.Params{clitext.ParamName: name}), nil
}

func (r mcpRegistry) unknown(name string) error {
	return r.fail(state.ErrUnknownMCPServer, clitext.MCPErrUnknown, clitext.Params{clitext.ParamName: name})
}

func (r mcpRegistry) restart(ctx context.Context, input contracts.Input) (string, error) {
	name := mcpNameOf(input)
	if name == "" {
		return "", r.fail(nil, clitext.MCPErrNoName, nil)
	}
	record, ok := r.store.FindMCPServer(name)
	if !ok {
		return "", r.unknown(name)
	}
	if record.Status == state.MCPDisabled {
		return "", r.fail(nil, clitext.MCPErrDisabled, clitext.Params{clitext.ParamName: name})
	}
	server, err := mcpregistry.Resolve(ctx, record, r.keeper)
	if err != nil {
		return "", r.signInFailure(err, name)
	}
	result := r.probe(ctx, server)
	updated, err := r.store.UpdateMCPServer(name, func(stored *state.MCPServer) {
		recordProbe(stored, result, server.Env)
	})
	if err != nil {
		return "", err
	}
	return r.text().Text(clitext.MCPRestarted, clitext.Params{clitext.ParamName: name, clitext.ParamStatus: r.statusText(updated.Status)}), nil
}

type mcpScope struct {
	agent    string
	session  string
	defaults bool
}

func (s mcpScope) chosen() int {
	count := 0
	for _, set := range []bool{s.agent != "", s.session != "", s.defaults} {
		if set {
			count++
		}
	}
	return count
}

func (r mcpRegistry) toggle(ctx context.Context, input contracts.Input, disabled bool) (string, error) {
	name := mcpNameOf(input)
	if name == "" {
		return "", r.fail(nil, clitext.MCPErrNoName, nil)
	}
	scope := mcpScope{agent: strings.TrimSpace(input.Get(paramAgent)), session: strings.TrimSpace(input.Get(paramSession)), defaults: input.Bool(paramMCPDefault)}
	if scope.chosen() > 1 {
		return "", r.fail(nil, clitext.MCPErrScope, nil)
	}
	if err := r.apply(ctx, scope, name, disabled); err != nil {
		return "", err
	}
	return r.toggled(scope, name, disabled), nil
}

func (r mcpRegistry) apply(ctx context.Context, scope mcpScope, name string, disabled bool) error {
	switch {
	case scope.agent != "":
		return r.useByAgent(ctx, scope.agent, name, disabled)
	case scope.session != "":
		return r.cutBySession(ctx, scope.session, name, disabled)
	case scope.defaults:
		return r.useByDefault(ctx, name, disabled)
	}
	if _, err := r.store.SetMCPDisabled(name, disabled); err != nil {
		return r.toggleFailure(err, name)
	}
	return nil
}

func (r mcpRegistry) useByAgent(ctx context.Context, agentName, name string, disabled bool) error {
	if _, ok := r.agents.Get(agentName); !ok {
		return &UnknownError{Kind: kindAgent, Name: agentName}
	}
	return r.changeUse(ctx, name, disabled, func(off bool) error {
		return r.store.SetMCPAgentUse(agentName, name, !off)
	})
}

func (r mcpRegistry) useByDefault(ctx context.Context, name string, disabled bool) error {
	return r.changeUse(ctx, name, disabled, func(off bool) error {
		return r.store.SetMCPDefaultUse(name, !off)
	})
}

func (r mcpRegistry) cutBySession(ctx context.Context, session, name string, disabled bool) error {
	if !r.sessionKnown(session) {
		return &NotFoundError{Kind: kindSession, Name: session}
	}
	return r.changeUse(ctx, name, disabled, func(off bool) error {
		return r.store.SetSessionMCPCut(session, name, off)
	})
}

func (r mcpRegistry) changeUse(ctx context.Context, name string, disabled bool, set func(off bool) error) error {
	err := r.refresher.ChangeMCPUse(ctx, func() error { return set(disabled) })
	if rollback, ok := errors.AsType[*manager.MCPRollbackError](err); ok {
		return r.rollbackFailure(rollback)
	}
	if refresh, ok := errors.AsType[*manager.MCPRefreshError](err); ok {
		return r.refreshFailure(refresh)
	}
	return r.toggleFailure(err, name)
}

func (r mcpRegistry) refreshFailure(refresh *manager.MCPRefreshError) error {
	lang := i18n.Resolve(r.lang())
	return localizedHostError{text: r.refreshText(lang, refresh), cause: refresh}
}

func (r mcpRegistry) refreshText(lang i18n.Language, refresh *manager.MCPRefreshError) string {
	params := clitext.Params{clitext.ParamSession: refresh.Session}
	header, err := r.cliMessages.Text(lang, clitext.MCPErrRefresh, params)
	if err != nil {
		return refresh.Error()
	}
	return header + ": " + r.problemText(lang, refresh.Err)
}

func (r mcpRegistry) rollbackFailure(rollback *manager.MCPRollbackError) error {
	lang := i18n.Resolve(r.lang())
	text, err := r.cliMessages.Text(lang, clitext.MCPErrRollback, nil)
	if err != nil {
		return rollback
	}
	also, err := r.cliMessages.Text(lang, clitext.MCPErrRollbackAlso, nil)
	if err != nil {
		return rollback
	}
	alsoText := also + r.cliMessages.CauseDetail(lang, localized.CauseError(r.problemText(lang, rollback.Rollback)))
	causes := errors.Join(localized.CauseError(r.problemText(lang, rollback.Cause)), localized.CauseError(alsoText))
	return localizedHostError{text: text + r.cliMessages.CauseDetail(lang, causes), cause: rollback}
}

func (r mcpRegistry) problemText(lang i18n.Language, err error) string {
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		parts := make([]string, 0, len(joined.Unwrap()))
		for _, inner := range joined.Unwrap() {
			parts = append(parts, r.problemText(lang, inner))
		}
		return strings.Join(parts, "; ")
	}
	if refresh, ok := errors.AsType[*manager.MCPRefreshError](err); ok {
		return r.refreshText(lang, refresh)
	}
	key, params, ok := manager.MaterializeProblem(err, "")
	if !ok {
		return err.Error()
	}
	text, textErr := r.cliMessages.Text(lang, key, params)
	if textErr != nil {
		return err.Error()
	}
	return text
}

func (r mcpRegistry) sessionKnown(session string) bool {
	sessions := r.store.SnapshotSessions()
	for idx := range sessions {
		if sessions[idx].Name == session {
			return true
		}
	}
	return false
}

func (r mcpRegistry) toggleFailure(err error, name string) error {
	if errors.Is(err, state.ErrUnknownMCPServer) {
		return r.unknown(name)
	}
	return err
}

func (r mcpRegistry) toggled(scope mcpScope, name string, disabled bool) string {
	text := r.text()
	switch {
	case scope.agent != "" && disabled:
		return text.Text(clitext.MCPDisabledAgent, clitext.Params{clitext.ParamName: name, clitext.ParamAgent: scope.agent})
	case scope.agent != "":
		return text.Text(clitext.MCPEnabledAgent, clitext.Params{clitext.ParamName: name, clitext.ParamAgent: scope.agent})
	case scope.session != "" && disabled:
		return text.Text(clitext.MCPDisabledSession, clitext.Params{clitext.ParamName: name, clitext.ParamSession: scope.session})
	case scope.session != "":
		return text.Text(clitext.MCPEnabledSession, clitext.Params{clitext.ParamName: name, clitext.ParamSession: scope.session})
	case scope.defaults && disabled:
		return text.Text(clitext.MCPDisabledDefault, clitext.Params{clitext.ParamName: name})
	case scope.defaults:
		return text.Text(clitext.MCPEnabledDefault, clitext.Params{clitext.ParamName: name})
	case disabled:
		return text.Text(clitext.MCPDisabled, clitext.Params{clitext.ParamName: name})
	}
	return text.Text(clitext.MCPEnabled, clitext.Params{clitext.ParamName: name})
}

func recordProbe(stored *state.MCPServer, result mcpweight.Result, env map[string]string) {
	stored.Cause, stored.Journal = "", ""
	if result.Measured {
		stored.Status = state.MCPConnected
		stored.Weight = &state.MCPWeight{Tools: result.Tools, Bytes: result.Bytes, Tokens: result.Tokens, ToolNames: result.ToolNames}
		return
	}
	stored.Status = state.MCPFailed
	stored.Cause = string(result.Cause)
	stored.Journal = lastLine(stderrTail(result.Stderr, env))
}

func stderrTail(window string, env map[string]string) string {
	return tailBytes(redactEnv(window, env), mcpStderrBytes)
}

func redactEnv(output string, env map[string]string) string {
	for _, value := range env {
		if value != "" {
			output = strings.ReplaceAll(output, value, mcpRedacted)
		}
	}
	return output
}

func tailBytes(output string, limit int) string {
	if len(output) <= limit {
		return output
	}
	start := len(output) - limit
	for start < len(output) && !utf8.RuneStart(output[start]) {
		start++
	}
	return output[start:]
}

func lastLine(output string) string {
	lines := strings.Split(strings.TrimSpace(output), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}

func (r mcpRegistry) importFile(ctx context.Context, input contracts.Input) (string, error) {
	from := input.Get(paramMCPFrom)
	raw, err := r.readImport(from)
	if err != nil {
		return "", err
	}
	tracked, err := agent.IsTrackedFile(ctx, from)
	if err != nil {
		return "", r.fail(err, clitext.MCPErrImportRead, clitext.Params{clitext.ParamFrom: from})
	}
	if tracked && !input.Bool(paramMCPTrust) {
		return "", &mcpImportTrackedError{From: from}
	}
	parsed, err := parseMCPImport(from, raw)
	if err != nil {
		return "", r.importParseFailure(err, from)
	}
	batch := mcpBatch{records: make([]state.MCPServer, 0, len(parsed)), envs: make(map[string]map[string]string, len(parsed))}
	for _, server := range parsed {
		record, err := r.fromAgentServer(server, from)
		if err != nil {
			return "", err
		}
		if err := r.checkEnvValues(server.Name, server.Env); err != nil {
			return "", err
		}
		batch.records = append(batch.records, record)
		batch.envs[server.Name] = server.Env
	}
	if err := r.persist(ctx, batch); err != nil {
		return "", err
	}
	return r.text().Text(clitext.MCPImported, clitext.Params{clitext.ParamCount: len(batch.records), clitext.ParamFrom: from}), nil
}

func (r mcpRegistry) readImport(from string) ([]byte, error) {
	path := filepath.Clean(from)
	linked, err := os.Lstat(path)
	if err != nil {
		return nil, r.fail(err, clitext.MCPErrImportRead, clitext.Params{clitext.ParamFrom: from})
	}
	if linked.Mode()&fs.ModeSymlink != 0 {
		return nil, r.fail(nil, clitext.MCPErrImportLink, clitext.Params{clitext.ParamFrom: from})
	}
	if !linked.Mode().IsRegular() {
		return nil, r.fail(nil, clitext.MCPErrImportNotFile, clitext.Params{clitext.ParamFrom: from})
	}
	file, err := openImportFile(path)
	if err != nil {
		return nil, r.fail(err, clitext.MCPErrImportRead, clitext.Params{clitext.ParamFrom: from})
	}
	defer closeRead(file)
	return r.readOpenedImport(file, linked, from)
}

func (r mcpRegistry) readOpenedImport(file *os.File, linked fs.FileInfo, from string) ([]byte, error) {
	opened, err := file.Stat()
	if err != nil {
		return nil, r.fail(err, clitext.MCPErrImportRead, clitext.Params{clitext.ParamFrom: from})
	}
	if !opened.Mode().IsRegular() || !os.SameFile(linked, opened) {
		return nil, r.fail(nil, clitext.MCPErrImportNotFile, clitext.Params{clitext.ParamFrom: from})
	}
	raw, err := io.ReadAll(io.LimitReader(file, mcpImportLimit+1))
	if err != nil {
		return nil, r.fail(err, clitext.MCPErrImportRead, clitext.Params{clitext.ParamFrom: from})
	}
	if len(raw) > mcpImportLimit {
		return nil, r.fail(nil, clitext.MCPErrImportTooLarge, clitext.Params{clitext.ParamFrom: from})
	}
	return raw, nil
}

func (r mcpRegistry) importParseFailure(err error, from string) error {
	var nameErr *agent.InvalidMCPNameError
	if errors.As(err, &nameErr) {
		return r.fail(err, clitext.MCPErrName, clitext.Params{clitext.ParamName: nameErr.Name})
	}
	var keyErr *agent.InvalidMCPEnvKeyError
	if errors.As(err, &keyErr) {
		return r.envFailure(err)
	}
	if key, params, ok := manager.PayloadProblem(err); ok {
		return r.fail(err, key, params)
	}
	return r.fail(err, clitext.MCPErrImportParse, clitext.Params{clitext.ParamFrom: from})
}

func firstDuplicate(store *state.State, servers []state.MCPServer) string {
	for idx := range servers {
		if _, ok := store.FindMCPServer(servers[idx].Name); ok {
			return servers[idx].Name
		}
	}
	return ""
}

func (r mcpRegistry) fromAgentServer(server agent.MCPServer, from string) (state.MCPServer, error) {
	transport, err := normalizeTransport(server.Transport())
	if err != nil {
		return state.MCPServer{}, r.transportFailure(err)
	}
	if !targetMatches(transport, server.Command, server.URL) {
		return state.MCPServer{}, r.fail(nil, clitext.MCPErrTarget, nil)
	}
	return state.MCPServer{Name: server.Name, Transport: transport, Command: server.Command, Args: server.Args, URL: server.URL, EnvKeys: slices.Sorted(maps.Keys(server.Env)), Origin: from, Status: state.MCPPending}, nil
}

func mcpNameOf(input contracts.Input) string {
	return strings.TrimSpace(firstOf(input.Get(paramName), input.Rest))
}

func mcpTransportOf(raw, command, url string) (string, error) {
	if strings.TrimSpace(raw) != "" {
		return normalizeTransport(strings.TrimSpace(raw))
	}
	if command != "" {
		return transportStdio, nil
	}
	if url != "" {
		return transportHTTP, nil
	}
	return transportStdio, nil
}

func mcpTransports() []string {
	return []string{transportStdio, transportHTTP, transportSSE}
}

func mcpToolRuleNames() []string {
	rules := state.MCPToolRules()
	names := make([]string, 0, len(rules))
	for _, rule := range rules {
		names = append(names, string(rule))
	}
	return names
}

func normalizeTransport(raw string) (string, error) {
	if slices.Contains(mcpTransports(), raw) {
		return raw, nil
	}
	if raw == transportURL {
		return transportHTTP, nil
	}
	return "", &mcpTransportError{Transport: raw}
}

func targetMatches(transport, command, url string) bool {
	if transport == transportStdio {
		return command != "" && url == ""
	}
	return url != "" && command == ""
}

func parseMCPArgs(raw string) ([]string, bool) {
	if strings.TrimSpace(raw) == "" {
		return nil, true
	}
	var args []string
	if err := json.Unmarshal([]byte(raw), &args); err != nil {
		return nil, false
	}
	return args, true
}

type mcpEnvSyntaxError struct {
	cause error
}

func (e *mcpEnvSyntaxError) Error() string {
	return e.cause.Error()
}

func (e *mcpEnvSyntaxError) Unwrap() error {
	return e.cause
}

func parseMCPEnv(server, raw string) (map[string]string, error) {
	if strings.TrimSpace(raw) == "" {
		return make(map[string]string), nil
	}
	var env map[string]string
	if err := json.Unmarshal([]byte(raw), &env); err != nil {
		return nil, &mcpEnvSyntaxError{cause: err}
	}
	for _, key := range slices.Sorted(maps.Keys(env)) {
		if err := agent.CheckMCPEnvKey(server, key); err != nil {
			return nil, err
		}
	}
	return env, nil
}
