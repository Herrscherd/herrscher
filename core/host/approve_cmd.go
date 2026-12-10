package host

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const approvalsFile = "APPROVALS"

var errScopeConflict = errors.New("--session and --always are two scopes: pick one")

type hookWriter func(ctx context.Context, session string) string

func addApproveCommands(reg *cli.Registry, messages *hostMessages, cliMessages *clitext.Messages, lang languageSource, warn io.Writer, hostState *state.State, agents *agent.Store, approvals *approvalTable, sessions *sessionTable, hook hookWriter) error {
	desk := newApprovalDesk(messages, lang, warn, hostState, agents, approvals, sessions)
	return addVerbs(
		reg,
		approveListVerb(cliMessages, lang, hostState, approvals),
		approveAllowVerb(cliMessages, lang, approvals),
		approveDenyVerb(cliMessages, lang, approvals),
		approveRuleVerb(cliMessages, lang, hostState),
		approveRulesVerb(cliMessages, lang, hostState),
		approveAskVerb(desk),
		approveModeVerb(cliMessages, hostState, lang, hook),
		sessionShellVerb(messages, lang, warn, hostState, agents, approvals, sessions),
	)
}

func approveListVerb(cliMessages *clitext.Messages, lang languageSource, hostState *state.State, approvals *approvalTable) contracts.Cmd {
	return contracts.New(nsApprove, "list").
		Help(clitext.CmdHelpApproveList).
		Do(func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
			visible := func(string) bool { return true }
			if caller := principalOf(ctx).Session; caller != "" {
				visible = func(session string) bool { return inSubtreeOf(hostState, caller, session) }
			}
			return cli.Data(listApprovals(cliMessages, lang(), approvals, visible, input.JSON))
		})
}

func listApprovals(cliMessages *clitext.Messages, lang i18n.Language, approvals *approvalTable, visible func(session string) bool, asJSON bool) (string, error) {
	pending := slices.DeleteFunc(pendingApprovals(approvals), func(entry PendingApproval) bool { return !visible(entry.Session) })
	sort.SliceStable(pending, func(left, job int) bool {
		if pending[left].Age != pending[job].Age {
			return pending[left].Age > pending[job].Age
		}
		return pending[left].ID < pending[job].ID
	})
	if asJSON {
		body, err := json.Marshal(pending)
		return string(body), err
	}
	if len(pending) == 0 {
		return replyText(cliMessages, lang).Text(clitext.HostApproveNone, nil), nil
	}
	var body strings.Builder
	for _, p := range pending {
		fmt.Fprintln(&body, textOrError(cliMessages.Text(lang, clitext.HostApproveRow, clitext.Params{clitext.ParamID: p.ID, clitext.ParamSession: p.Session, clitext.ParamTool: p.Tool, clitext.ParamSubject: p.Subject, clitext.ParamAge: p.Age.String()})))
	}
	return strings.TrimRight(body.String(), "\n"), nil
}

func approveAllowVerb(cliMessages *clitext.Messages, lang languageSource, approvals *approvalTable) contracts.Cmd {
	return contracts.New(nsApprove, verbAllow).
		Help(clitext.CmdHelpApproveAllow).
		ValueParam("id", clitext.CmdParamApproveAllowID, false).
		Param(paramSession, clitext.CmdParamApproveAllowSession, false).
		Param("always", clitext.CmdParamApproveAllowAlways, false).
		Do(func(_ context.Context, in contracts.Input) (contracts.Result, error) {
			approvalID, scope, err := allowOperands(in)
			if err != nil {
				return contracts.Result{}, err
			}
			if !settleApproval(approvals, approvalID, approvalAnswer{scope: scope}) {
				return contracts.Result{}, &requestNotWaitingError{ID: approvalID}
			}
			return contracts.DataResult(replyText(cliMessages, lang()).Text(clitext.HostApproveAllowed, clitext.Params{clitext.ParamID: approvalID})), nil
		})
}

func allowOperands(input contracts.Input) (string, approvalScope, error) {
	operands := append([]string{}, input.Rest...)
	if id := input.Get("id"); id != "" {
		operands = append([]string{id}, operands...)
	}
	var scopes []approvalScope
	for _, flag := range []struct {
		name  string
		scope approvalScope
	}{{paramSession, scopeSession}, {"always", scopeAlways}} {
		value := input.Get(flag.name)
		if value == "" {
			continue
		}
		scopes = append(scopes, flag.scope)
		if value != "true" {
			operands = append(operands, value)
		}
	}
	if len(scopes) > 1 {
		return "", 0, errScopeConflict
	}
	if len(operands) == 0 {
		return "", 0, errRequestNameMissing
	}
	scope := scopeOnce
	if len(scopes) == 1 {
		scope = scopes[0]
	}
	return operands[0], scope, nil
}

func approveDenyVerb(cliMessages *clitext.Messages, lang languageSource, approvals *approvalTable) contracts.Cmd {
	return contracts.New(nsApprove, verbDeny).
		Help(clitext.CmdHelpApproveDeny).
		ValueParam("id", clitext.CmdParamApproveDenyID, false).
		ValueParam(paramReason, clitext.CmdParamApproveDenyReason, false).
		Do(func(_ context.Context, input contracts.Input) (contracts.Result, error) {
			approvalID := firstOf(input.Get("id"), input.Rest)
			if approvalID == "" {
				return contracts.Result{}, errRequestNameMissing
			}
			answer := approvalAnswer{scope: scopeDeny, reason: approvals.operatorRefusal(input.Get(paramReason))}
			if !settleApproval(approvals, approvalID, answer) {
				return contracts.Result{}, &requestNotWaitingError{ID: approvalID}
			}
			return contracts.DataResult(replyText(cliMessages, lang()).Text(clitext.HostApproveDenied, clitext.Params{clitext.ParamID: approvalID})), nil
		})
}

func approveRulesVerb(cliMessages *clitext.Messages, lang languageSource, store *state.State) contracts.Cmd {
	return contracts.New(nsApprove, "rules").
		Help(clitext.CmdHelpApproveRules).
		ValueParam(paramSession, clitext.CmdParamApproveRulesSession, false).
		Do(func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
			session := firstOf(input.Get(paramSession), input.Rest)
			if session == "" {
				session = principalOf(ctx).Session
			}
			if session == "" {
				return cli.Data(listApprovalRules(cliMessages, lang(), store, input.JSON))
			}
			return cli.Data(listSessionRules(cliMessages, lang(), store, session, input.JSON))
		})
}

func approveRuleVerb(cliMessages *clitext.Messages, lang languageSource, store *state.State) contracts.Cmd {
	return contracts.New(nsApprove, "rule").
		Help(clitext.CmdHelpApproveRule).
		ValueParam("rule", clitext.CmdParamApproveRuleRule, false).
		ValueParam("rm", clitext.CmdParamApproveRuleRm, false).
		ValueParam(paramSession, clitext.CmdParamApproveRuleSession, false).
		Do(func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
			scope := strings.TrimSpace(input.Get(paramSession))
			if caller := principalOf(ctx).Session; caller != "" {
				if scope == "" {
					scope = caller
				}
				if !inSubtreeOf(store, caller, scope) {
					return contracts.Result{}, &accessDeniedError{Reason: fmt.Sprintf("herrscher: `approve rule` names session %q, and you are session %q. A session reaches itself and the sessions it delegated, nothing else.", scope, caller)}
				}
			}
			removal, raw := ruleArgs(input)
			if noRuleNamed(removal, raw) {
				return contracts.Result{}, errApproveRuleUsesRules
			}
			if scope != "" {
				return cli.Data(sessionApprovalRule(cliMessages, lang(), store, scope, removal, raw))
			}
			if removal != "" {
				return cli.Data(removeApprovalRule(cliMessages, lang(), store, removal))
			}
			return cli.Data(addApprovalRule(cliMessages, lang(), store, raw))
		})
}

func sessionApprovalRule(cliMessages *clitext.Messages, lang i18n.Language, store *state.State, session, removal, raw string) (string, error) {
	if _, err := rulesOfSession(store, session); err != nil {
		return "", err
	}
	if removal != "" {
		return removeSessionApprovalRule(cliMessages, lang, store, session, removal)
	}
	parsed, err := approval.ParseRule(raw)
	if err != nil {
		return "", err
	}
	if _, err := store.AddSessionApprovalRule(session, parsed.String()); err != nil {
		return "", err
	}
	return replyText(cliMessages, lang).Text(clitext.HostApproveRuleSessionAdded, clitext.Params{clitext.ParamRule: parsed.String(), clitext.ParamName: session}), nil
}

func removeSessionApprovalRule(cliMessages *clitext.Messages, lang i18n.Language, store *state.State, session, raw string) (string, error) {
	parsed, err := approval.ParseRule(raw)
	if err != nil {
		return "", err
	}
	removed, err := store.RemoveSessionApprovalRule(session, parsed.String())
	if err != nil {
		return "", err
	}
	if !removed {
		return "", &noSuchRuleError{Rule: parsed.String()}
	}
	return replyText(cliMessages, lang).Text(clitext.HostApproveRuleRemoved, clitext.Params{clitext.ParamRule: parsed.String()}), nil
}

func listSessionRules(cliMessages *clitext.Messages, lang i18n.Language, store *state.State, session string, asJSON bool) (string, error) {
	rules, err := rulesOfSession(store, session)
	if err != nil {
		return "", err
	}
	return renderRules(cliMessages, lang, rules, asJSON)
}

func rulesOfSession(store *state.State, session string) ([]string, error) {
	rules, found := store.SessionApprovalRules(session)
	if !found {
		return nil, &NotFoundError{Kind: kindSession, Name: session}
	}
	return rules, nil
}

func removeApprovalRule(cliMessages *clitext.Messages, lang i18n.Language, store *state.State, raw string) (string, error) {
	parsed, err := approval.ParseRule(raw)
	if err != nil {
		return "", err
	}
	removed, err := store.RemoveApprovalRule(parsed.String())
	if err != nil {
		return "", err
	}
	if !removed {
		return "", &noSuchRuleError{Rule: parsed.String()}
	}
	return replyText(cliMessages, lang).Text(clitext.HostApproveRuleRemoved, clitext.Params{clitext.ParamRule: parsed.String()}), nil
}

func listApprovalRules(cliMessages *clitext.Messages, lang i18n.Language, st *state.State, asJSON bool) (string, error) {
	return renderRules(cliMessages, lang, st.ApprovalRules(), asJSON)
}

func renderRules(cliMessages *clitext.Messages, lang i18n.Language, rules []string, asJSON bool) (string, error) {
	if asJSON {
		if rules == nil {
			rules = []string{}
		}
		encoded, err := json.Marshal(rules)
		return string(encoded), err
	}
	if len(rules) == 0 {
		return replyText(cliMessages, lang).Text(clitext.HostApproveRuleNone, nil), nil
	}
	return "- " + strings.Join(rules, "\n- "), nil
}

func addApprovalRule(cliMessages *clitext.Messages, lang i18n.Language, store *state.State, raw string) (string, error) {
	parsed, err := approval.ParseRule(raw)
	if err != nil {
		return "", err
	}
	if err := store.AddApprovalRule(parsed.String()); err != nil {
		return "", err
	}
	return replyText(cliMessages, lang).Text(clitext.HostApproveRuleAdded, clitext.Params{clitext.ParamRule: parsed.String()}), nil
}

func approveAskVerb(desk *approvalDesk) contracts.Cmd {
	return contracts.New(nsApprove, "ask").
		Help(clitext.CmdHelpApproveAsk).
		ValueParam(paramSession, clitext.CmdParamApproveAskSession, true).
		ValueParam("tool", clitext.CmdParamApproveAskTool, true).
		ValueParam("subject", clitext.CmdParamApproveAskSubject, false).
		Do(func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
			session := strings.TrimSpace(input.Get(paramSession))
			if !desk.sessions.tokenMatches(session, callerTokenFrom(ctx)) {
				return contracts.Result{}, wrapHost(desk.messages, errApproveAskUnauthenticated, "approve.ask_unauthenticated", map[string]any{nameParam: session})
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
		})
}

func approveModeVerb(cliMessages *clitext.Messages, store *state.State, lang languageSource, hook hookWriter) contracts.Cmd {
	return contracts.New(nsApprove, "mode").
		Help(clitext.CmdHelpApproveMode).
		ValueParam(paramSession, clitext.CmdParamApproveModeSession, false).
		ValueParam("mode", clitext.CmdParamApproveModeMode, false).
		Do(func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
			reply, err := setApprovalMode(cliMessages, store, lang(), input)
			if err == nil && hook != nil {
				reply += hook(ctx, parseModeOperands(input).session)
			}
			return cli.Data(reply, err)
		})
}

func setApprovalMode(cliMessages *clitext.Messages, store *state.State, operator i18n.Language, in contracts.Input) (string, error) {
	ops := parseModeOperands(in)
	name, mode := ops.session, ops.mode
	if name == "" || mode == "" {
		return "", errApproveModeUsage
	}
	parsed, ok := approval.ParseMode(mode)
	if !ok {
		return "", &unknownModeError{Mode: mode}
	}
	if err := store.SetSessionApprovals(name, mode); err != nil {
		return "", err
	}
	text := replyText(cliMessages, namedSessionLanguage(store, name, operator))
	params := clitext.Params{clitext.ParamName: name, clitext.ParamMode: mode}
	if parsed == approval.ModeSmart && !riskModelConfigured() {
		return text.Text(clitext.HostApproveSmartNoBackend, params), nil
	}
	return text.Text(clitext.HostApproveModeSet, params), nil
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

func firstOf(flag string, rest []string) string {
	if v := strings.TrimSpace(flag); v != "" {
		return v
	}
	if len(rest) > 0 {
		return strings.TrimSpace(rest[0])
	}
	return ""
}

func readAgentPolicy(messages *hostMessages, lang languageSource, warn io.Writer, home string) approval.Policy {
	if home == "" {
		return nil
	}
	path := filepath.Join(home, approvalsFile)
	buf, err := os.ReadFile(path)
	if err != nil {
		if !os.IsNotExist(err) {
			warnLive(messages, warn, lang, "warn.approvals_unreadable", map[string]any{pathParam: path, detailParam: err})
		}
		return nil
	}
	pol, errs := approval.ParsePolicy(string(buf))
	for _, e := range errs {
		warnLive(messages, warn, lang, "warn.approvals_file", map[string]any{pathParam: path, detailParam: e})
	}
	return pol
}

func sessionPolicy(messages *hostMessages, lang languageSource, warn io.Writer, hostState *state.State, agents *agent.Store, session string) (approval.Policy, approval.Mode) {
	var daemon approval.Policy
	own, _ := hostState.SessionApprovalRules(session)
	for _, raw := range append(hostState.ApprovalRules(), own...) {
		rule, err := approval.ParseRule(raw)
		if err != nil {
			warnLive(messages, warn, lang, "warn.approvals_state_rule", map[string]any{ruleParam: raw, detailParam: err})
			continue
		}
		daemon = append(daemon, rule)
	}
	daemon = append(daemon, mcpToolPolicy(hostState)...)
	var mode approval.Mode
	var home string
	sessions := hostState.SnapshotSessions()
	for idx := range sessions {
		entry := sessions[idx]
		if entry.Name == session {
			mode, _ = approval.ParseMode(entry.Approvals)
			if agents != nil && entry.Agent != "" {
				if a, ok := agents.Get(entry.Agent); ok {
					home = a.Home
				}
			}
			break
		}
	}
	return approval.Merge(daemon, readAgentPolicy(messages, lang, warn, home)), mode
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

func mcpToolDecision(rule state.MCPToolRule) (approval.Decision, bool) {
	switch rule {
	case state.MCPToolAuto:
		return approval.Allow, true
	case state.MCPToolAsk:
		return approval.Ask, true
	case state.MCPToolNever:
		return approval.Deny, true
	}
	return 0, false
}
