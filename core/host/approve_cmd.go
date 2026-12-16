package host

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/manager"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/localized"
)

const approvalsFile = "APPROVALS"

var errScopeConflict = localized.NewSentinel(clitext.HostFaultScopeConflict, "--session and --always are two scopes: pick one")

type hookWriter func(ctx context.Context, session string) string

func addApproveCommands(reg *cli.Registry, messages *hostMessages, cliMessages *clitext.Messages, lang languageSource, warn io.Writer, hostState *state.State, agents *agent.Store, approvals *approvalTable, sessions *sessionTable, hook hookWriter) error {
	desk := newApprovalDesk(messages, lang, warn, hostState, agents, approvals, sessions)
	return addVerbs(
		reg,
		approveListVerb(cliMessages, lang, hostState, approvals, sessions),
		approveGrantedVerb(hostState),
		approveAllowVerb(cliMessages, lang, approvals, hostState, sessions),
		approveDenyVerb(cliMessages, lang, approvals, hostState, sessions),
		approveRuleVerb(cliMessages, lang, hostState),
		approveRulesVerb(cliMessages, lang, hostState),
		approveDefaultsVerb(cliMessages, lang, hostState),
		approveAskVerb(desk),
		approveModeVerb(cliMessages, hostState, lang, hook),
		sessionShellVerb(messages, lang, warn, hostState, agents, approvals, sessions),
	)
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
	scope := scopeOnce
	if len(scopes) == 1 {
		scope = scopes[0]
	}
	return operands[0], scope, nil
}

func approveRulesVerb(cliMessages *clitext.Messages, lang languageSource, store *state.State) contracts.Cmd {
	return contracts.New(nsApprove, "rules").Reads().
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
	return contracts.New(nsApprove, "rule").Access(nsApprove, contracts.LevelAdmin).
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
	views := make([]ruleView, 0, len(rules))
	for _, rule := range rules {
		views = append(views, ruleView{Rule: rule, Origin: state.OriginSession})
	}
	return renderRules(cliMessages, lang, views, asJSON)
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
	if isLockedRule(parsed.String()) {
		return "", lockedRuleRefusal(cliMessages, lang, parsed.String())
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

func lockedRuleRefusal(cliMessages *clitext.Messages, lang i18n.Language, rule string) error {
	return localizedHostError{text: renderText(cliMessages, lang, clitext.HostFaultApproveRuleLocked, clitext.Params{clitext.ParamRule: rule}), cause: lockedRuleError{Rule: rule}}
}

func isLockedRule(rule string) bool {
	locked, _ := parseLockedRules(configuredLockedRules())
	for _, lockedRule := range locked {
		if lockedRule.String() == rule {
			return true
		}
	}
	return false
}

func configuredLockedRules() []string {
	cfg, err := config.Load(config.DefaultPath())
	if err != nil {
		return nil
	}
	return cfg.LockedRules()
}

type lockedRuleIssue struct {
	raw string
	err error
}

func parseLockedRules(raw []string) ([]approval.Rule, []lockedRuleIssue) {
	var rules []approval.Rule
	var issues []lockedRuleIssue
	for _, text := range raw {
		rule, err := approval.ParseRule(text)
		if err != nil {
			issues = append(issues, lockedRuleIssue{raw: text, err: err})
			continue
		}
		rules = append(rules, rule)
	}
	return rules, issues
}

func listApprovalRules(cliMessages *clitext.Messages, lang i18n.Language, hostState *state.State, asJSON bool) (string, error) {
	views := lockedRuleViews()
	for _, entry := range hostState.ApprovalRuleEntries() {
		if hasRule(views, entry.Rule) {
			continue
		}
		views = append(views, ruleView{Rule: entry.Rule, Origin: entry.Origin, Date: dateText(entry.Added)})
	}
	return renderRules(cliMessages, lang, views, asJSON)
}

func lockedRuleViews() []ruleView {
	locked, _ := parseLockedRules(configuredLockedRules())
	views := make([]ruleView, 0, len(locked))
	for _, rule := range locked {
		views = append(views, ruleView{Rule: rule.String(), Origin: state.OriginLocked})
	}
	return views
}

func hasRule(views []ruleView, rule string) bool {
	for _, view := range views {
		if view.Rule == rule {
			return true
		}
	}
	return false
}

func dateText(added time.Time) string {
	if added.IsZero() {
		return ""
	}
	return added.Format(time.RFC3339)
}

type ruleView struct {
	Rule   string `json:"rule"`
	Origin string `json:"origin"`
	Date   string `json:"date"`
}

func renderRules(cliMessages *clitext.Messages, lang i18n.Language, views []ruleView, asJSON bool) (string, error) {
	if asJSON {
		if views == nil {
			views = []ruleView{}
		}
		encoded, err := json.Marshal(views)
		return string(encoded), err
	}
	if len(views) == 0 {
		return replyText(cliMessages, lang).Text(clitext.HostApproveRuleNone, nil), nil
	}
	texts := make([]string, 0, len(views))
	for _, view := range views {
		texts = append(texts, view.Rule)
	}
	return "- " + strings.Join(texts, "\n- "), nil
}

func addApprovalRule(cliMessages *clitext.Messages, lang i18n.Language, store *state.State, raw string) (string, error) {
	parsed, err := approval.ParseRule(raw)
	if err != nil {
		return "", err
	}
	if err := store.AddApprovalRuleFrom(parsed.String(), state.OriginManual); err != nil {
		return "", err
	}
	return replyText(cliMessages, lang).Text(clitext.HostApproveRuleAdded, clitext.Params{clitext.ParamRule: parsed.String()}), nil
}

func approveAskVerb(desk *approvalDesk) contracts.Cmd {
	return contracts.New(nsApprove, "ask").Access(nsApprove, contracts.LevelSend).
		Help(clitext.CmdHelpApproveAsk).
		ValueParam(paramSession, clitext.CmdParamApproveAskSession, true).
		ValueParam("tool", clitext.CmdParamApproveAskTool, true).
		ValueParam("subject", clitext.CmdParamApproveAskSubject, false).
		Do(func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
			session := strings.TrimSpace(input.Get(paramSession))
			if !desk.sessions.tokenMatches(session, callerTokenFrom(ctx)) {
				return contracts.Result{}, nameRefusal(desk.messages, errApproveAskUnauthenticated, msgApproveAskUnauthenticated, contracts.CodeApproveAskUnauthenticated, session)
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
	return contracts.New(nsApprove, "mode").Access(nsApprove, contracts.LevelAdmin).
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
		return "", approveModeUsageError(cliMessages, operator)
	}
	parsed, ok := approval.ParseMode(mode)
	if !ok {
		return "", unknownApproveModeError(cliMessages, operator, mode)
	}
	if _, err := manager.CheckSessionMode(store, GateFor, name, mode); err != nil {
		return "", err
	}
	if err := store.SetSessionApprovals(name, mode); err != nil {
		return "", err
	}
	text := replyText(cliMessages, namedSessionLanguage(store, name, operator))
	params := clitext.Params{clitext.ParamName: name, clitext.ParamMode: mode}
	if parsed == approval.ModeSmart && !riskModelConfigured() {
		return text.Text(clitext.HostApproveSmartNoBackend, params), nil
	}
	return text.Text(clitext.SessionModeSet, params), nil
}

func approveModeUsageError(cliMessages *clitext.Messages, lang i18n.Language) error {
	return localizedHostError{text: renderText(cliMessages, lang, clitext.HostFaultApproveModeUsage, clitext.Params{clitext.ParamModes: approval.ModeNames("|")}), cause: approveModeSyntaxError{}}
}

func addApprovalModeHelp(reg *cli.Registry) {
	reg.SetHelpParams(clitext.CmdHelpApproveMode, approvalModeHelpParams(", "))
	reg.SetHelpParams(clitext.CmdHelpSessionSetMode, approvalModeHelpParams(", "))
	reg.SetHelpParams(clitext.CmdParamSessionCreateApprovals, approvalModeHelpParams(", "))
	reg.SetHelpParams(clitext.CmdParamApproveModeMode, approvalModeHelpParams(" | "))
	reg.SetHelpParams(clitext.CmdParamSessionSetModeMode, approvalModeHelpParams(" | "))
}

func approvalModeHelpParams(sep string) clitext.Params {
	return clitext.Params{clitext.ParamModes: approval.ModeNames(sep)}
}

func unknownApproveModeError(cliMessages *clitext.Messages, lang i18n.Language, mode string) error {
	params := clitext.Params{clitext.ParamMode: mode, clitext.ParamModes: approval.ModeNames(", ")}
	return localizedHostError{text: renderText(cliMessages, lang, clitext.HostFaultApproveModeUnknown, params), cause: &unknownModeError{Mode: mode}}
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
			warnLive(messages, warn, lang, msgWarnApprovalsUnreadable, map[string]any{pathParam: path, detailParam: err})
		}
		return nil
	}
	pol, errs := approval.ParsePolicy(string(buf))
	for _, e := range errs {
		warnLive(messages, warn, lang, msgWarnApprovalsFile, map[string]any{pathParam: path, detailParam: e})
	}
	return pol
}

func sessionPolicy(messages *hostMessages, lang languageSource, warn io.Writer, hostState *state.State, agents *agent.Store, session string) (approval.Policy, approval.Mode) {
	daemon := stateRulesPolicy(messages, lang, warn, hostState, session)
	daemon = append(daemon, lockedRulesPolicy(messages, lang, warn)...)
	daemon = append(daemon, mcpToolPolicy(hostState)...)
	daemon = append(daemon, subagentPolicy(hostState)...)
	mode, home := sessionModeAndHome(hostState, agents, session)
	return approval.Merge(daemon, readAgentPolicy(messages, lang, warn, home)), mode
}

func stateRulesPolicy(messages *hostMessages, lang languageSource, warn io.Writer, hostState *state.State, session string) approval.Policy {
	own, _ := hostState.SessionApprovalRules(session)
	var policy approval.Policy
	for _, raw := range append(hostState.ApprovalRules(), own...) {
		rule, err := approval.ParseRule(raw)
		if err != nil {
			warnLive(messages, warn, lang, msgWarnApprovalsStateRule, map[string]any{ruleParam: raw, detailParam: err})
			continue
		}
		policy = append(policy, rule)
	}
	return policy
}

func lockedRulesPolicy(messages *hostMessages, lang languageSource, warn io.Writer) approval.Policy {
	locked, lockedIssues := parseLockedRules(configuredLockedRules())
	for _, issue := range lockedIssues {
		warnLive(messages, warn, lang, msgWarnApprovalsLockedRule, map[string]any{ruleParam: issue.raw, detailParam: issue.err})
	}
	return locked
}

func subagentPolicy(hostState *state.State) approval.Policy {
	if hostState.ExecutionDefaults().Subagents {
		return nil
	}
	var policy approval.Policy
	for _, tool := range approval.SubagentTools() {
		policy = append(policy, approval.Rule{Decision: approval.Deny, Tool: tool})
	}
	return policy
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
