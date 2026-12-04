package host

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/mcpweight"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	verbMCPAdd     = "add"
	verbMCPList    = "list"
	verbMCPRemove  = "remove"
	verbMCPRestart = "restart"
	verbMCPImport  = "import"
	paramMCPCmd    = "command"
	paramMCPArgs   = "args"
	paramMCPURL    = "url"
	paramMCPTrans  = "transport"
	paramMCPEnv    = "env"
	paramMCPFrom   = "from"
	mcpRedacted    = "***"
	transportStdio = "stdio"
	transportHTTP  = "http"
	transportSSE   = "sse"
	transportURL   = "url"
)

type mcpTransportError struct {
	Transport string
}

func (e *mcpTransportError) Error() string {
	return fmt.Sprintf("mcp: transport %q is not supported", e.Transport)
}

type mcpProbe func(context.Context, agent.MCPServer) mcpweight.Result

type mcpRegistry struct {
	cliMessages *clitext.Messages
	lang        languageSource
	store       *state.State
	probe       mcpProbe
}

func mcpRegistryVerbs(cliMessages *clitext.Messages, lang languageSource, store *state.State, probe mcpProbe) []contracts.Cmd {
	registry := mcpRegistry{cliMessages: cliMessages, lang: lang, store: store, probe: probe}
	return []contracts.Cmd{
		registry.addVerb(),
		registry.listVerb(),
		registry.removeVerb(),
		registry.restartVerb(),
		registry.importVerb(),
	}
}

func (r mcpRegistry) addVerb() contracts.Cmd {
	return contracts.New(nsMCP, verbMCPAdd).
		Help(clitext.CmdHelpMCPAdd).
		ValueParam(paramName, clitext.CmdParamMCPName, false).
		ValueParam(paramMCPCmd, clitext.CmdParamMCPCommand, false).
		ValueParam(paramMCPArgs, clitext.CmdParamMCPArgs, false).
		ValueParam(paramMCPURL, clitext.CmdParamMCPURL, false).
		ValueParam(paramMCPTrans, clitext.CmdParamMCPTransport, false).
		ValueParam(paramMCPEnv, clitext.CmdParamMCPEnv, false).
		Do(func(_ context.Context, input contracts.Input) (contracts.Result, error) {
			return cli.Data(r.add(input))
		})
}

func (r mcpRegistry) listVerb() contracts.Cmd {
	return contracts.New(nsMCP, verbMCPList).
		Help(clitext.CmdHelpMCPList).
		Reads().
		Do(func(_ context.Context, _ contracts.Input) (contracts.Result, error) {
			return cli.Data(r.list(), nil)
		})
}

func (r mcpRegistry) removeVerb() contracts.Cmd {
	return contracts.New(nsMCP, verbMCPRemove).
		Help(clitext.CmdHelpMCPRemove).
		ValueParam(paramName, clitext.CmdParamMCPName, false).
		Do(func(_ context.Context, input contracts.Input) (contracts.Result, error) {
			return cli.Data(r.remove(input))
		})
}

func (r mcpRegistry) restartVerb() contracts.Cmd {
	return contracts.New(nsMCP, verbMCPRestart).
		Help(clitext.CmdHelpMCPRestart).
		ValueParam(paramName, clitext.CmdParamMCPName, false).
		Do(func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
			return cli.Data(r.restart(ctx, input))
		})
}

func (r mcpRegistry) importVerb() contracts.Cmd {
	return contracts.New(nsMCP, verbMCPImport).
		Help(clitext.CmdHelpMCPImport).
		ValueParam(paramMCPFrom, clitext.CmdParamMCPFrom, true).
		Do(func(_ context.Context, input contracts.Input) (contracts.Result, error) {
			return cli.Data(r.importFile(input))
		})
}

func (r mcpRegistry) text() *clitext.Translator {
	return replyText(r.cliMessages, r.lang())
}

func (r mcpRegistry) fail(cause error, key clitext.Key, params clitext.Params) error {
	return r.cliMessages.Failure(i18n.Resolve(r.lang()), cause, key, params)
}

func (r mcpRegistry) add(input contracts.Input) (string, error) {
	name := mcpNameOf(input)
	if name == "" {
		return "", r.fail(nil, clitext.MCPErrNoName, nil)
	}
	server, err := r.serverFromInput(name, input)
	if err != nil {
		return "", err
	}
	if err := r.store.AddMCPServers([]state.MCPServer{server}); err != nil {
		return "", r.duplicate(err, name)
	}
	return r.text().Text(clitext.MCPAdded, clitext.Params{clitext.ParamName: name}), nil
}

func (r mcpRegistry) serverFromInput(name string, input contracts.Input) (state.MCPServer, error) {
	command := strings.TrimSpace(input.Get(paramMCPCmd))
	url := strings.TrimSpace(input.Get(paramMCPURL))
	transport, err := mcpTransportOf(input.Get(paramMCPTrans), command, url)
	if err != nil {
		return state.MCPServer{}, r.transportFailure(err)
	}
	if !targetMatches(transport, command, url) {
		return state.MCPServer{}, r.fail(nil, clitext.MCPErrTarget, nil)
	}
	args, ok := parseMCPArgs(input.Get(paramMCPArgs))
	if !ok {
		return state.MCPServer{}, r.fail(nil, clitext.MCPErrArgs, nil)
	}
	env, ok := parseMCPEnv(input.Get(paramMCPEnv))
	if !ok {
		return state.MCPServer{}, r.fail(nil, clitext.MCPErrEnv, nil)
	}
	return state.MCPServer{Name: name, Transport: transport, Command: command, Args: args, URL: url, Env: env, Status: state.MCPPending}, nil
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
		return r.fail(err, clitext.MCPErrTransport, clitext.Params{clitext.ParamTransport: transportErr.Transport})
	}
	return err
}

func (r mcpRegistry) list() string {
	text := r.text()
	servers := r.store.SnapshotMCPServers()
	if len(servers) == 0 {
		return text.Text(clitext.MCPListNone, nil)
	}
	var body strings.Builder
	for idx := range servers {
		server := servers[idx]
		_, _ = body.WriteString(text.Text(clitext.MCPListLine, clitext.Params{
			clitext.ParamName:      server.Name,
			clitext.ParamTransport: server.Transport,
			clitext.ParamStatus:    r.statusText(server.Status),
		}) + "\n")
		if names := server.EnvNames(); len(names) > 0 {
			_, _ = body.WriteString(text.Text(clitext.MCPListEnv, clitext.Params{clitext.ParamNames: strings.Join(names, ", ")}) + "\n")
		}
		if server.Status == state.MCPFailed {
			_, _ = body.WriteString(text.Text(clitext.MCPListCause, clitext.Params{clitext.ParamReason: text.Text(mcpWeightCauseKey(mcpweight.Cause(server.Cause)), nil)}) + "\n")
		}
		if server.Journal != "" {
			_, _ = body.WriteString(text.Text(clitext.MCPListJournal, clitext.Params{clitext.ParamStderr: server.Journal}) + "\n")
		}
	}
	return strings.TrimSuffix(body.String(), "\n")
}

func (r mcpRegistry) statusText(status state.MCPStatus) string {
	keys := map[state.MCPStatus]clitext.Key{
		state.MCPPending:   clitext.MCPStatusPending,
		state.MCPConnected: clitext.MCPStatusConnected,
		state.MCPFailed:    clitext.MCPStatusFailed,
	}
	return r.text().Text(keys[status], nil)
}

func (r mcpRegistry) remove(input contracts.Input) (string, error) {
	name := mcpNameOf(input)
	if name == "" {
		return "", r.fail(nil, clitext.MCPErrNoName, nil)
	}
	found, err := r.store.RemoveMCPServer(name)
	if err != nil {
		return "", err
	}
	if !found {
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
	server, ok := r.store.FindMCPServer(name)
	if !ok {
		return "", r.unknown(name)
	}
	result := r.probe(ctx, agentServerOf(server))
	updated, err := r.store.UpdateMCPServer(name, func(stored *state.MCPServer) {
		recordProbe(stored, result, server.Env)
	})
	if err != nil {
		return "", err
	}
	return r.text().Text(clitext.MCPRestarted, clitext.Params{clitext.ParamName: name, clitext.ParamStatus: r.statusText(updated.Status)}), nil
}

func recordProbe(stored *state.MCPServer, result mcpweight.Result, env map[string]string) {
	stored.Cause, stored.Journal = "", ""
	if result.Measured {
		stored.Status = state.MCPConnected
		return
	}
	stored.Status = state.MCPFailed
	stored.Cause = string(result.Cause)
	stored.Journal = lastLine(redactEnv(result.Stderr, env))
}

func redactEnv(output string, env map[string]string) string {
	for _, value := range env {
		if value != "" {
			output = strings.ReplaceAll(output, value, mcpRedacted)
		}
	}
	return output
}

func lastLine(output string) string {
	lines := strings.Split(strings.TrimSpace(output), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}

func (r mcpRegistry) importFile(input contracts.Input) (string, error) {
	from := input.Get(paramMCPFrom)
	raw, err := os.ReadFile(filepath.Clean(from))
	if err != nil {
		return "", r.fail(err, clitext.MCPErrImportRead, clitext.Params{clitext.ParamFrom: from})
	}
	parsed, err := parseMCPImport(from, raw)
	if err != nil {
		return "", r.fail(err, clitext.MCPErrImportParse, clitext.Params{clitext.ParamFrom: from})
	}
	servers := make([]state.MCPServer, 0, len(parsed))
	for _, server := range parsed {
		registered, err := r.fromAgentServer(server)
		if err != nil {
			return "", err
		}
		servers = append(servers, registered)
	}
	if err := r.store.AddMCPServers(servers); err != nil {
		return "", r.duplicate(err, firstDuplicate(r.store, servers))
	}
	return r.text().Text(clitext.MCPImported, clitext.Params{clitext.ParamCount: len(servers), clitext.ParamFrom: from}), nil
}

func firstDuplicate(store *state.State, servers []state.MCPServer) string {
	for idx := range servers {
		if _, ok := store.FindMCPServer(servers[idx].Name); ok {
			return servers[idx].Name
		}
	}
	return ""
}

func (r mcpRegistry) fromAgentServer(server agent.MCPServer) (state.MCPServer, error) {
	transport, err := normalizeTransport(server.Transport())
	if err != nil {
		return state.MCPServer{}, r.transportFailure(err)
	}
	return state.MCPServer{Name: server.Name, Transport: transport, Command: server.Command, Args: server.Args, URL: server.URL, Env: server.Env, Status: state.MCPPending}, nil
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

func normalizeTransport(raw string) (string, error) {
	switch raw {
	case transportStdio, transportHTTP, transportSSE:
		return raw, nil
	case transportURL:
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

func parseMCPEnv(raw string) (map[string]string, bool) {
	if strings.TrimSpace(raw) == "" {
		return nil, true
	}
	var env map[string]string
	if err := json.Unmarshal([]byte(raw), &env); err != nil {
		return nil, false
	}
	return env, true
}

func agentServerOf(server state.MCPServer) agent.MCPServer {
	return agent.MCPServer{Name: server.Name, Type: server.Transport, URL: server.URL, Command: server.Command, Args: server.Args, Env: server.Env}
}

func probeMCPServer(ctx context.Context, server agent.MCPServer) mcpweight.Result {
	return mcpweight.Measure(ctx, server, mcpweight.DefaultTimeout)
}
