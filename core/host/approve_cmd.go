package host

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"path/filepath"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/manager"
	"github.com/Herrscherd/herrscher/core/internal/mcp"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/localized"
	"github.com/Herrscherd/herrscher/internal/atomicfile"
)

const approvalsFile = "APPROVALS"

var errScopeConflict = localized.NewSentinel(clitext.HostFaultScopeConflict, "--session and --always are two scopes: pick one")

type hookWriter func(ctx context.Context, session string) string

func allowOperands(input contracts.Input) (string, approvaldesk.Scope, error) {
	operands := append([]string{}, input.Rest...)
	if id := input.Get("id"); id != "" {
		operands = append([]string{id}, operands...)
	}
	var scopes []approvaldesk.Scope
	for _, flag := range []struct {
		name  string
		scope approvaldesk.Scope
	}{{paramSession, approvaldesk.ForSession}, {"always", approvaldesk.Always}} {
		value := input.Get(flag.name)
		if value == "" {
			continue
		}
		scopes = append(scopes, flag.scope)
		if value != valueTrue {
			operands = append(operands, value)
		}
	}
	if len(scopes) > 1 {
		return "", 0, errScopeConflict
	}
	if len(operands) == 0 {
		return "", 0, errRequestNameMissing
	}
	scope := approvaldesk.Once
	if len(scopes) == 1 {
		scope = scopes[0]
	}
	return operands[0], scope, nil
}

func approveAskRun(desk *approvalDesk) approveRunner {
	return func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		session := strings.TrimSpace(input.Get(paramSession))
		if !desk.sessions.tokenMatches(session, authz.CallerToken(ctx)) {
			return contracts.Result{}, clitext.RefuseNamed(desk.messages, errApproveAskUnauthenticated, clitext.ApproveAskUnauthenticated, contracts.CodeApproveAskUnauthenticated, session)
		}
		req := approval.Request{
			Tool:    strings.TrimSpace(input.Get("tool")),
			Subject: input.Get("subject"),
		}
		decision, reason := desk.decideFor(ctx, tokenConsumer, session, req)
		payload, err := json.Marshal(struct {
			Decision string `json:"decision"`
			Reason   string `json:"reason,omitempty"`
		}{Decision: decision.String(), Reason: reason})
		return contracts.DataResult(string(payload)), err
	}
}

func approveModeRun(messages *clitext.Messages, store *state.State, lang languageSource, hook hookWriter) approveRunner {
	return func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		reply, err := setApprovalMode(messages, store, lang(), input)
		if err == nil && hook != nil {
			reply += hook(ctx, parseModeOperands(input).session)
		}
		return cli.Data(reply, err)
	}
}

func setApprovalMode(messages *clitext.Messages, store *state.State, operator i18n.Language, in contracts.Input) (string, error) {
	ops := parseModeOperands(in)
	name, mode := ops.session, ops.mode
	if name == "" || mode == "" {
		return "", approveModeUsageError(messages, namedSessionLanguage(store, name, operator))
	}
	parsed, ok := approval.ParseMode(mode)
	if !ok {
		return "", unknownApproveModeError(messages, namedSessionLanguage(store, name, operator), mode)
	}
	if _, err := manager.CheckSessionMode(store, GateFor, name, mode); err != nil {
		return "", err
	}
	if err := store.SetSessionApprovals(name, mode); err != nil {
		return "", err
	}
	text := messages.For(namedSessionLanguage(store, name, operator))
	params := clitext.Params{clitext.ParamName: name, clitext.ParamMode: mode}
	if parsed == approval.ModeSmart && !riskModelConfigured() {
		return text.Text(clitext.HostApproveSmartNoBackend, params), nil
	}
	return text.Text(clitext.SessionModeSet, params), nil
}

func approveModeUsageError(messages *clitext.Messages, lang i18n.Language) error {
	return cli.Phrase(messages.Line(lang, clitext.HostFaultApproveModeUsage, clitext.Params{clitext.ParamModes: clitext.Pipes(approval.ModeNames())}), approveModeSyntaxError{})
}

func unknownApproveModeError(messages *clitext.Messages, lang i18n.Language, mode string) error {
	params := clitext.Params{clitext.ParamMode: mode, clitext.ParamModes: clitext.Choices(approval.ModeNames())}
	return cli.Phrase(messages.Line(lang, clitext.HostFaultApproveModeUnknown, params), &unknownModeError{Mode: mode})
}

type modeOperands struct {
	session string
	mode    string
}

func parseModeOperands(input contracts.Input) modeOperands {
	rest := input.Rest
	name := strings.TrimSpace(input.Get(paramSession))
	if name == "" && len(rest) > 0 {
		name, rest = strings.TrimSpace(rest[0]), rest[1:]
	}
	mode := strings.TrimSpace(input.Get("mode"))
	if mode == "" && len(rest) > 0 {
		mode = strings.TrimSpace(rest[len(rest)-1])
	}
	return modeOperands{session: name, mode: mode}
}

func readAgentPolicy(messages *clitext.Messages, lang languageSource, warn io.Writer, home string) approval.Policy {
	if home == "" {
		return nil
	}
	path := filepath.Join(home, approvalsFile)
	buf, err := atomicfile.ReadIn(home, approvalsFile)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			warnLiveCaused(messages, warn, lang, err, clitext.WarnApprovalsUnreadable, map[string]any{clitext.ParamVaultPath: path})
		}
		return nil
	}
	pol, errs := approval.ParsePolicy(string(buf))
	for _, e := range errs {
		warnLiveCaused(messages, warn, lang, e, clitext.WarnApprovalsFile, map[string]any{clitext.ParamVaultPath: path})
	}
	return pol
}

func sessionPolicy(messages *clitext.Messages, lang languageSource, warn io.Writer, hostState *state.State, agents *agent.Store, session string) (approval.Policy, approval.Mode) {
	daemon := standingPolicy(messages, lang, warn, hostState, session)
	daemon = append(daemon, mcpToolPolicy(hostState)...)
	daemon = append(daemon, subagentPolicy(hostState)...)
	mode, home := sessionModeAndHome(hostState, agents, session)
	return approval.Merge(daemon, readAgentPolicy(messages, lang, warn, home)), mode
}

func subagentPolicy(hostState *state.State) approval.Policy {
	if hostState.ExecutionDefaults().Subagents {
		return nil
	}
	return approval.WithoutSubagents()
}

func sessionModeAndHome(hostState *state.State, agents *agent.Store, session string) (approval.Mode, string) {
	var mode approval.Mode
	var home string
	sessions := hostState.SnapshotSessions()
	for idx := range sessions {
		entry := sessions[idx]
		if entry.Name == session {
			mode, _ = approval.ParseMode(entry.Approvals)
			home = homeOfAgent(agents, entry.Agent)
			break
		}
	}
	return mode, home
}

func homeOfAgent(agents *agent.Store, name string) string {
	if agents == nil || name == "" {
		return ""
	}
	found, ok := agents.Get(name)
	if !ok {
		return ""
	}
	return found.Home
}

func mcpToolPolicy(hostState *state.State) approval.Policy {
	var policy approval.Policy
	servers := hostState.SnapshotMCPServers()
	for position := range servers {
		for tool, rule := range servers[position].ToolRules {
			if decision, ok := mcpToolDecision(rule); ok {
				policy = append(policy, approval.Rule{Decision: decision, Tool: approval.MCPTool(servers[position].Name, tool)})
			}
		}
	}
	return policy
}

func mcpToolDecision(rule mcp.ToolRule) (approval.Decision, bool) {
	switch rule {
	case mcp.ToolAuto:
		return approval.Allow, true
	case mcp.ToolAsk:
		return approval.Ask, true
	case mcp.ToolNever:
		return approval.Deny, true
	}
	return 0, false
}
