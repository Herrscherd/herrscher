package host

import (
	"errors"
	"fmt"
	"io/fs"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/localized"
)

// ErrStateLockBusy reports a command that writes the state under its lock while another process holds that lock and no daemon answered.
var ErrStateLockBusy = localized.NewSentinel(clitext.HostFaultStateLockBusy, "the state lock is held by another process (a daemon starting, or another herrscher command) and no daemon answered on the command socket: retry in a moment")

var (
	errRequestNameMissing          = localized.NewSentinel(clitext.HostFaultRequestNameMissing, "name a request (see `approve list`)")
	errApproveRuleUsesRules        = localized.NewSentinel(clitext.HostFaultApproveRuleUsesRules, "approve rule writes or removes a rule: name one, or list the rules with `approve rules`")
	errMemoryLocateUnsupported     = localized.NewSentinel(clitext.HostFaultMemoryLocateUnsupported, "memory backend does not support locate")
	errMemoryForgetUnsupported     = localized.NewSentinel(clitext.HostFaultMemoryForgetUnsupported, "memory backend does not support forget")
	errMemoryRecallsNotCleared     = localized.NewSentinel(clitext.HostFaultMemoryRecallsNotCleared, "the memory is forgotten but its recall count could not be cleared: see the log")
	errCommandSocketEmpty          = localized.NewSentinel(clitext.HostFaultCommandSocketEmpty, "command socket: empty response")
	errCommandSocketAbsent         = localized.NewSentinel(clitext.HostFaultCommandSocketAbsent, "no daemon listens on the command socket")
	errApprovalNotOwned            = localized.NewSentinel(clitext.HostFaultApprovalNotOwned, "approval belongs to another session")
	errApprovalPickMalformed       = localized.NewSentinel(clitext.HostFaultApprovalPickMalformed, "approval pick is malformed")
	errProtocolMismatch            = localized.NewSentinel(clitext.HostFaultProtocolMismatch, "command socket: daemon speaks another protocol version")
	errEventProtocolMismatch       = localized.NewSentinel(clitext.HostFaultEventProtocolMismatch, "events socket: daemon speaks another protocol version")
	errDaemonRequired              = localized.NewSentinel(clitext.HostFaultDaemonRequired, "this command needs the running herrscher daemon, and none answered on the command socket")
	errNoGatewayPlugin             = localized.NewSentinel(clitext.HostFaultNoGatewayPlugin, "no gateway plugin registered")
	errGatewayFactoryEmpty         = localized.NewSentinel(clitext.HostFaultGatewayFactoryEmpty, "factory returned no gateway")
	errHostNameMissing             = localized.NewSentinel(clitext.HostFaultHostNameMissing, "a host needs a name")
	errLocalHostReserved           = localized.NewSentinel(clitext.HostFaultLocalHostReserved, "`local` is this machine and always exists: it cannot be registered")
	errNoMemoryPlugin              = localized.NewSentinel(clitext.HostFaultNoMemoryPlugin, "memory: no memory plugin registered")
	errPrincipalMissing            = localized.NewSentinel(clitext.HostFaultPrincipalMissing, "name a principal (see `role list`)")
	errPrincipalExample            = localized.NewSentinel(clitext.HostFaultPrincipalExample, "name a principal: a refusal spells it, e.g. chat:1234")
	errLocalPrincipalRole          = localized.NewSentinel(clitext.HostFaultLocalPrincipalRole, "`"+authz.LocalPrincipal+"` is the daemon's own socket, and opening it already needs the daemon's uid: it is always `owner`")
	errSourceNotSet                = localized.NewSentinel(clitext.HostFaultSourceNotSet, "no source set; run /set source <path> first")
	errWorktreeSubcommand          = localized.NewSentinel(clitext.HostFaultWorktreeSubcommand, "worktree: want one of create, pre-existing, remove, materialize")
	errWorktreeMaterializeRequired = localized.NewSentinel(clitext.HostFaultWorktreeMaterializeRequired, "worktree materialize: --worktree is required")
	errWorktreeSessionsRead        = localized.NewSentinel(clitext.HostFaultWorktreeSessionsRead, "worktree: cannot read the sessions directory")
	errSeedTimeout                 = localized.NewSentinel(clitext.HostFaultSeedTimeout, "seed timeout")
	errSeedArchivedSession         = localized.NewSentinel(clitext.HostFaultSeedArchivedSession, "seed refused: the session is archived")
	errSeedRefusedBudget           = localized.NewSentinel(clitext.HostFaultSeedRefusedBudget, "seed refused: the budget ceiling is reached, the seed did not run")
	errSeedAbandoned               = localized.NewSentinel(clitext.HostFaultSeedAbandoned, "seed abandoned: the session stopped before the seed ran")
	errNoBackendPlugin             = localized.NewSentinel(clitext.HostFaultNoBackendPlugin, "no backend plugin registered")
	errDefaultBackendUnset         = localized.NewSentinel(clitext.HostFaultDefaultBackendUnset, "several backends are registered and none is chosen: set HERRSCHER_BACKEND to one of them")
	errHostNoneRegistered          = localized.NewSentinel(clitext.HostFaultHostNoneRegistered, "name a host: none is registered yet, add one with `host add <name> --ssh <target> --workspace <path>`")
	errGatewayOnlyNoModel          = localized.NewSentinel(clitext.HostFaultGatewayOnlyNoModel, "the gateway-only route policy forbids a spawn with no model: it would run on this machine's own vendor login")
	errFanoutNoTasks               = localized.NewSentinel(clitext.HostFaultFanoutNoTasks, "fanout: no tasks")
	errRouteEmptyTask              = localized.NewSentinel(clitext.HostFaultRouteEmptyTask, "route: empty task")
	errRouteNoAgent                = localized.NewSentinel(clitext.HostFaultRouteNoAgent, "route: no agent matches task")
	errSealExpectedPositive        = localized.NewSentinel(clitext.HostFaultSealExpectedPositive, "seal refused: expected must be > 0")
)

// NotFoundError reports that no entity of Kind is registered under Name.
type NotFoundError struct {
	Kind string
	Name string
}

func (e *NotFoundError) Error() string {
	return fmt.Sprintf("no %s named %q", e.Kind, e.Name)
}

// Notice returns the notice that renders NotFoundError in the caller's language.
func (e *NotFoundError) Notice() contracts.Notice {
	switch e.Kind {
	case kindSession, liveSessionKind:
		return namedNotice(contracts.CodeSessionNotFound, e.Name)
	case kindAgent:
		return namedNotice(contracts.CodeAgentNotFound, e.Name)
	case kindSchedule:
		return namedNotice(contracts.CodeScheduleNotFound, e.Name)
	}
	return contracts.Notice{Code: contracts.CodeEntityNotFound, Args: []contracts.Arg{contracts.Text("Kind", e.Kind), contracts.Text("Name", e.Name)}}
}

// UnknownError reports that Name is not a known entity of Kind.
type UnknownError struct {
	Kind string
	Name string
}

func (e *UnknownError) Error() string {
	return fmt.Sprintf("unknown %s %q", e.Kind, e.Name)
}

// Notice returns the notice that renders UnknownError in the caller's language.
func (e *UnknownError) Notice() contracts.Notice {
	if e.Kind == kindAgent {
		return namedNotice(contracts.CodeUnknownAgent, e.Name)
	}
	return contracts.Notice{Code: contracts.CodeEntityUnknown, Args: []contracts.Arg{contracts.Text("Kind", e.Kind), contracts.Text("Name", e.Name)}}
}

func namedNotice(code contracts.Code, name string) contracts.Notice {
	return contracts.Notice{Code: code, Args: []contracts.Arg{contracts.Text("Name", name)}}
}

type hostRefusalError struct {
	messages *hostMessages
	key      messageKey
	params   map[string]any
	notice   contracts.Notice
	cause    error
}

func (e *hostRefusalError) Error() string {
	if e == nil {
		return nilErrorText
	}
	return e.render(e.messages, i18n.English)
}

func (e *hostRefusalError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.cause
}

func (e *hostRefusalError) Notice() contracts.Notice {
	return e.notice
}

func (e *hostRefusalError) render(messages *hostMessages, lang i18n.Language) string {
	return messages.text(lang, e.key, e.params)
}

func nameRefusal(messages *hostMessages, cause error, key messageKey, code contracts.Code, name string) error {
	return &hostRefusalError{messages: messages, key: key, params: map[string]any{nameParam: name}, notice: namedNotice(code, name), cause: cause}
}

func requestNotWaitingRefusal(messages *hostMessages, id string) error {
	return &hostRefusalError{messages: messages, key: msgApprovalRequestNotWaiting, params: map[string]any{"Request": id}, notice: contracts.Notice{Code: contracts.CodeRequestNotWaiting, Args: []contracts.Arg{contracts.Text("Request", id)}}}
}

type choiceRefusedError struct {
	Name string
}

func (e *choiceRefusedError) Error() string {
	return fmt.Sprintf("session %q did not take this choice", e.Name)
}

func (e *choiceRefusedError) Unwrap() error {
	return errNoPendingChoice
}

func (e *choiceRefusedError) Notice() contracts.Notice {
	return namedNotice(contracts.CodeChoiceRefused, e.Name)
}

func (e *choiceRefusedError) render(messages *hostMessages, lang i18n.Language) string {
	return messages.text(lang, msgSessionChoiceRefused, map[string]any{nameParam: e.Name})
}

type noSuchRuleError struct {
	Rule string
}

func (e *noSuchRuleError) Error() string {
	return "no such rule: " + e.Rule
}

var errConnectionAuthConflict = localized.NewSentinel(clitext.HostFaultConnectionAuthConflict, "connection add: --subscription declares a subscription login, which stores no token: drop --token or --subscription")

type lockedRuleError struct {
	Rule string
}

func (e lockedRuleError) Error() string {
	return "locked rule: " + e.Rule
}

type approveModeSyntaxError struct{}

func (approveModeSyntaxError) Error() string {
	return "usage: approve mode <session> <" + clitext.Pipes(approval.ModeNames()) + ">"
}

type unknownModeError struct {
	Mode string
}

func (e *unknownModeError) Error() string {
	return fmt.Sprintf("unknown mode %q: %s", e.Mode, clitext.Choices(approval.ModeNames()).Text(i18n.English))
}

var (
	errScopedAnswerRole = localized.NewSentinel(clitext.FaultScopedAnswerRole, "a standing answer, with --always or --session, needs the owner or the operator role")
	errHumanAnswerRole  = localized.NewSentinel(clitext.FaultHumanAnswerRole, "a request about herrscher's devices or roles is answered by the owner only")
	errVerbUndeclared   = localized.NewSentinel(clitext.FaultVerbUndeclared, "this verb declares no resource or level, so only the owner runs it: a plugin verb needs its resource and level declared in herrscher-contracts before a role other than owner can run it")
	errRoleNeedsLocal   = localized.NewSentinel(clitext.FaultRoleNeedsLocal, "the role verbs need a role table: until one exists only the local operator runs them, so grant the first role from the local shell with `role grant`")
)

type approvalPersonError struct {
	person string
}

func (e *approvalPersonError) Error() string {
	return "this approval is addressed to " + e.person + "; only an owner, or an operator or device linked to " + e.person + ", may answer it"
}

type accessDeniedError struct {
	Reason  string
	Refusal authz.Refusal
}

func (e *accessDeniedError) Error() string {
	if e.Reason != "" {
		return e.Reason
	}
	return "herrscher: `" + e.Refusal.Verb + "` is refused"
}

type modelNotRedirectableError struct {
	Model   string
	Backend string
}

func (e *modelNotRedirectableError) Error() string {
	return fmt.Sprintf("model %q is routed through the gateway but backend %q cannot be redirected", e.Model, e.Backend)
}

type unknownModelError struct {
	Model  string
	Policy string
	Logins []pendingLogin
}

func (e *unknownModelError) Error() string {
	text := fmt.Sprintf("unknown model %q (not offered under route policy %q)", e.Model, e.Policy)
	if len(e.Logins) == 0 {
		return text
	}
	return text + "; not signed in: " + joinLogins(e.Logins)
}

func (e *unknownModelError) render(messages *hostMessages, lang i18n.Language) string {
	params := map[string]any{modelParam: e.Model, "Policy": e.Policy}
	if len(e.Logins) == 0 {
		return messages.text(lang, msgModelUnknown, params)
	}
	params["Logins"] = joinLogins(e.Logins)
	return messages.text(lang, msgModelUnknownSignedOut, params)
}

type noTurnInFlightError struct {
	Session string
}

func (e *noTurnInFlightError) Error() string {
	return fmt.Sprintf("session %q has no turn in flight", e.Session)
}

type commandSocketError struct {
	Message string
	output  string
}

func (e *commandSocketError) Error() string {
	return e.Message
}

func (e *commandSocketError) PartialOutput() string {
	return e.output
}

type noticedSocketError struct {
	commandSocketError

	notice contracts.Notice
}

func (e *noticedSocketError) Notice() contracts.Notice {
	return e.notice
}

type pluginRefusedError struct {
	Kind   string
	Reason error
}

func (e *pluginRefusedError) Error() string {
	if e == nil {
		return nilErrorText
	}
	return fmt.Sprintf("plugin %q refused: %v", e.Kind, e.Reason)
}

func (e *pluginRefusedError) Unwrap() error {
	return e.Reason
}

func (e *pluginRefusedError) render(messages *hostMessages, lang i18n.Language) string {
	return messages.text(lang, msgPluginRefused, map[string]any{nameParam: e.Kind, reasonParam: e.Reason.Error()})
}

type pluginKindReservedError struct {
	messages *hostMessages
	Kind     string
}

func (e *pluginKindReservedError) Error() string {
	if e == nil {
		return nilErrorText
	}
	return e.render(e.messages, i18n.English)
}

func (e *pluginKindReservedError) render(messages *hostMessages, lang i18n.Language) string {
	return messages.text(lang, msgPluginKindReserved, map[string]any{nameParam: e.Kind})
}

type pluginKindClaimedError struct {
	messages *hostMessages
	Kind     string
}

func (e *pluginKindClaimedError) Error() string {
	if e == nil {
		return nilErrorText
	}
	return e.render(e.messages, i18n.English)
}

func (e *pluginKindClaimedError) render(messages *hostMessages, lang i18n.Language) string {
	return messages.text(lang, msgPluginKindClaimedByConnector, map[string]any{nameParam: e.Kind})
}

type pluginPathOverlapError struct {
	messages *hostMessages
	Path     string
	Existing string
}

func (e *pluginPathOverlapError) Error() string {
	if e == nil {
		return nilErrorText
	}
	return e.render(e.messages, i18n.English)
}

func (e *pluginPathOverlapError) render(messages *hostMessages, lang i18n.Language) string {
	return messages.text(lang, msgPluginPathOverlap, map[string]any{pathParam: e.Path, "Existing": e.Existing})
}

type pluginMemoryFamilyError struct {
	messages *hostMessages
	Path     string
	Families string
}

func (e *pluginMemoryFamilyError) Error() string {
	if e == nil {
		return nilErrorText
	}
	return e.render(e.messages, i18n.English)
}

func (e *pluginMemoryFamilyError) render(messages *hostMessages, lang i18n.Language) string {
	return messages.text(lang, msgPluginMemoryFamilyClosed, map[string]any{pathParam: e.Path, familiesParam: e.Families})
}

type daemonNotRunningError struct {
	Socket string
}

func (e *daemonNotRunningError) Error() string {
	if e.Socket == "" {
		return errDaemonInstanceUnrecorded.Error()
	}
	return "no herrscher daemon is listening on " + e.Socket
}

func (e *daemonNotRunningError) Unwrap() error {
	if e.Socket == "" {
		return errDaemonInstanceUnrecorded
	}
	return nil
}

type noGatewayError struct {
	Reasons string
}

func (e *noGatewayError) Error() string {
	return "no gateway available: " + e.Reasons
}

type modelBackendMismatchError struct {
	Model     string
	Owner     string
	Requested string
}

func (e *modelBackendMismatchError) Error() string {
	return fmt.Sprintf("model %q belongs to backend %q, but backend %q was requested; pick a model offered by %q or switch the vendor", e.Model, e.Owner, e.Requested, e.Requested)
}

func (e *modelBackendMismatchError) render(messages *hostMessages, lang i18n.Language) string {
	return messages.text(lang, msgModelBackendMismatch, map[string]any{modelParam: e.Model, "Owner": e.Owner, "Requested": e.Requested})
}

type unsupportedEffortError struct {
	Model   string
	Effort  string
	Offered []string
}

func (e *unsupportedEffortError) Error() string {
	if len(e.Offered) == 0 {
		return fmt.Sprintf("model %q takes no effort level, drop --effort", e.Model)
	}
	return fmt.Sprintf("effort %q is not offered by model %q (offered: %s)", e.Effort, e.Model, clitext.Choices(e.Offered).Text(i18n.English))
}

func (e *unsupportedEffortError) render(messages *hostMessages, lang i18n.Language) string {
	if len(e.Offered) == 0 {
		return messages.text(lang, msgModelEffortNone, map[string]any{modelParam: e.Model})
	}
	return messages.text(lang, msgModelEffortUnsupported, map[string]any{modelParam: e.Model, "Effort": e.Effort, "Offered": clitext.Choices(e.Offered).Text(lang)})
}

type effortNeedsModelError struct {
	Effort string
}

func (e *effortNeedsModelError) Error() string {
	return fmt.Sprintf("effort %q needs a model, pass --model or set a default model", e.Effort)
}

func (e *effortNeedsModelError) render(messages *hostMessages, lang i18n.Language) string {
	return messages.text(lang, msgModelEffortNeedsModel, map[string]any{"Effort": e.Effort})
}

type effortAlreadySetError struct{}

func (e *effortAlreadySetError) Error() string {
	return "the command already sets --effort, drop one of the two"
}

func (e *effortAlreadySetError) render(messages *hostMessages, lang i18n.Language) string {
	return messages.text(lang, msgModelEffortSet, nil)
}

type unknownWorkerRoleError struct {
	Agent string
	Role  string
}

func (e *unknownWorkerRoleError) Error() string {
	return fmt.Sprintf("role %q is not configured for agent %q", e.Role, e.Agent)
}

func (e *unknownWorkerRoleError) render(messages *hostMessages, lang i18n.Language) string {
	return messages.text(lang, msgDelegateUnknownRole, map[string]any{agentParam: e.Agent, roleParam: e.Role})
}

type emptySlashRoleError struct {
	Agent string
}

func (e *emptySlashRoleError) Error() string {
	return fmt.Sprintf("agent %q is named with a slash but no role follows it: name the role after the slash, or remove the slash", e.Agent)
}

func (e *emptySlashRoleError) render(messages *hostMessages, lang i18n.Language) string {
	return messages.text(lang, msgDelegateEmptySlashRole, map[string]any{agentParam: e.Agent})
}

type noAgentNameError struct{}

func (e *noAgentNameError) Error() string {
	return "no agent is named before the slash: name the agent, then its role after the slash"
}

func (e *noAgentNameError) render(messages *hostMessages, lang i18n.Language) string {
	return messages.text(lang, msgDelegateNoAgentName, nil)
}

type noVendorRoleError struct {
	Agent string
	Role  string
	Model string
}

func (e *noVendorRoleError) Error() string {
	return fmt.Sprintf("as %s/%s (model %s): no backend resolves, so the model cannot be checked", e.Agent, e.Role, e.Model)
}

func (e *noVendorRoleError) render(messages *hostMessages, lang i18n.Language) string {
	return messages.text(lang, msgDelegateNoVendor, map[string]any{agentParam: e.Agent, roleParam: e.Role, modelParam: e.Model})
}

type roleModelMismatchError struct {
	Agent     string
	Role      string
	Requested string
	Mapped    string
}

func (e *roleModelMismatchError) Error() string {
	return fmt.Sprintf("model %q is not the one mapped to role %q of agent %q, which is %q", e.Requested, e.Role, e.Agent, e.Mapped)
}

func (e *roleModelMismatchError) render(messages *hostMessages, lang i18n.Language) string {
	return messages.text(lang, msgDelegateModelMismatch, map[string]any{agentParam: e.Agent, roleParam: e.Role, "Requested": e.Requested, "Mapped": e.Mapped})
}

type noRoleAgentError struct {
	Role string
}

func (e *noRoleAgentError) Error() string {
	return fmt.Sprintf("no agent declares role %q and matches the task", e.Role)
}

func (e *noRoleAgentError) render(messages *hostMessages, lang i18n.Language) string {
	return messages.text(lang, msgRouteNoRoleAgent, map[string]any{roleParam: e.Role})
}

type roleConflictError struct {
	Agent string
	Role  string
	Slash string
}

func (e *roleConflictError) Error() string {
	return fmt.Sprintf("agent %q is named with role %q and with role %q, name only one role", e.Agent, e.Slash, e.Role)
}

func (e *roleConflictError) render(messages *hostMessages, lang i18n.Language) string {
	return messages.text(lang, msgDelegateRoleConflict, map[string]any{agentParam: e.Agent, roleParam: e.Role, "Slash": e.Slash})
}

type modelWithoutRoleError struct {
	Agent string
	Model string
}

func (e *modelWithoutRoleError) Error() string {
	return fmt.Sprintf("model %q needs a worker role of agent %q, name one as %s/<role>", e.Model, e.Agent, e.Agent)
}

func (e *modelWithoutRoleError) render(messages *hostMessages, lang i18n.Language) string {
	return messages.text(lang, msgDelegateModelWithoutRole, map[string]any{agentParam: e.Agent, modelParam: e.Model})
}

type workerModelsError struct {
	messages *hostMessages
	Agent    string
	Cause    error
}

func (e *workerModelsError) Error() string {
	return e.render(e.messages, i18n.English)
}

func (e *workerModelsError) render(messages *hostMessages, lang i18n.Language) string {
	var refused *agent.WorkerModelsError
	if errors.As(e.Cause, &refused) {
		if refused.Err != nil {
			return messages.text(lang, unreadableKey(refused.Err), map[string]any{nameParam: e.Agent})
		}
		if key, known := workerModelKey(refused.Reason); known {
			return messages.text(lang, key, map[string]any{nameParam: e.Agent, lineParam: refused.Line})
		}
	}
	return messages.text(lang, msgWorkerModelsUnreadableOther, map[string]any{nameParam: e.Agent})
}

func unreadableKey(err error) messageKey {
	switch {
	case errors.Is(err, fs.ErrPermission):
		return msgWorkerModelsUnreadablePermission
	case errors.Is(err, agent.ErrWorkerModelsIsDirectory):
		return msgWorkerModelsUnreadableDirectory
	case errors.Is(err, agent.ErrWorkerModelsDanglingLink):
		return msgWorkerModelsUnreadableDanglingLink
	}
	return msgWorkerModelsUnreadableOther
}

func workerModelKey(reason agent.WorkerModelsReason) (messageKey, bool) {
	switch reason {
	case agent.WorkerModelsMissingSeparator:
		return msgWorkerModelsMissingSeparator, true
	case agent.WorkerModelsInvalidRole:
		return msgWorkerModelsInvalidRole, true
	case agent.WorkerModelsInvalidModel:
		return msgWorkerModelsInvalidModel, true
	case agent.WorkerModelsDuplicateRole:
		return msgWorkerModelsDuplicateRole, true
	}
	return "", false
}

type noRoleError struct {
	Principal string
}

func (e *noRoleError) Error() string {
	return e.Principal + " holds no role"
}

type roleRefusal interface {
	error
	refusalKey() clitext.Key
	refusalParams(lang i18n.Language) clitext.Params
}

func englishRefusal(refusal roleRefusal) string {
	text, err := clitext.Text(i18n.English, refusal.refusalKey(), refusal.refusalParams(i18n.English))
	if err != nil {
		return err.Error()
	}
	return text
}

type sessionRoleError struct {
	Principal string
}

func (e *sessionRoleError) Error() string { return englishRefusal(e) }

func (e *sessionRoleError) refusalKey() clitext.Key { return clitext.AuthzRoleGrantSession }

func (e *sessionRoleError) refusalParams(_ i18n.Language) clitext.Params {
	return clitext.Params{clitext.ParamPrincipal: fmt.Sprintf("%#q", e.Principal)}
}

type roleRequiredError struct {
	Grantable []string
}

func (e *roleRequiredError) Error() string { return englishRefusal(e) }

func (e *roleRequiredError) refusalKey() clitext.Key { return clitext.AuthzRoleGrantRequired }

func (e *roleRequiredError) refusalParams(lang i18n.Language) clitext.Params {
	return clitext.Params{clitext.ParamChoices: clitext.Choices(e.Grantable).Text(lang)}
}

type unknownRoleError struct {
	Role      string
	Grantable []string
}

func (e *unknownRoleError) Error() string { return englishRefusal(e) }

func (e *unknownRoleError) refusalKey() clitext.Key { return clitext.AuthzRoleGrantUnknown }

func (e *unknownRoleError) refusalParams(lang i18n.Language) clitext.Params {
	return clitext.Params{clitext.ParamName: e.Role, clitext.ParamChoices: clitext.Choices(e.Grantable).Text(lang)}
}

type scheduleExistsError struct {
	Name string
}

func (e *scheduleExistsError) Error() string {
	return fmt.Sprintf("a schedule named %q already exists", e.Name)
}

type scheduleBusyError struct {
	Name string
}

func (e *scheduleBusyError) Error() string {
	return fmt.Sprintf("schedule %q already has a turn in flight", e.Name)
}

type noDaemonToFireError struct {
	Name string
}

func (e *noDaemonToFireError) Error() string {
	return fmt.Sprintf("no running daemon to fire %q: `schedule run` needs `herrscher serve`", e.Name)
}

type taskNotTakenError struct {
	Schedule string
}

func (e *taskNotTakenError) Error() string {
	return fmt.Sprintf("schedule %q: no session took the task, see the daemon log", e.Schedule)
}

type invalidDurationError struct {
	Source string
	Value  string
}

func (e *invalidDurationError) Error() string {
	return fmt.Sprintf("%s %q is not a duration (try 90s or 30m)", e.Source, e.Value)
}

type nonPositiveDurationError struct {
	Source   string
	Duration time.Duration
}

func (e *nonPositiveDurationError) Error() string {
	return fmt.Sprintf("%s must be positive, got %s", e.Source, e.Duration)
}

type durationOutOfRangeError struct {
	Source   string
	Duration time.Duration
	Min      time.Duration
	Max      time.Duration
}

func (e *durationOutOfRangeError) Error() string {
	return fmt.Sprintf("%s must be between %s and %s, got %s", e.Source, e.Min, e.Max, e.Duration)
}

type worktreeFlagsError struct {
	Sub string
}

func (e *worktreeFlagsError) Error() string {
	return fmt.Sprintf("worktree %s: --repo and --name are required", e.Sub)
}

type worktreeInstanceError struct {
	text string
}

func (e *worktreeInstanceError) Error() string { return e.text }

type unknownWorktreeSubcommandError struct {
	Sub string
}

func (e *unknownWorktreeSubcommandError) Error() string {
	return fmt.Sprintf("worktree: unknown subcommand %q (want create, pre-existing, remove or materialize)", e.Sub)
}

type uncommittedError struct {
	Role string
	Name string
}

func (e *uncommittedError) Error() string {
	return fmt.Sprintf("%s %q has uncommitted changes; commit first", e.Role, e.Name)
}

type noIsolatedWorktreeError struct {
	Session string
}

func (e *noIsolatedWorktreeError) Error() string {
	return fmt.Sprintf("session %q has no isolated worktree to continue", e.Session)
}

type freeNameExhaustedError struct {
	Base  string
	Tries int
}

func (e *freeNameExhaustedError) Error() string {
	return fmt.Sprintf("no free session name for %q after %d tries", e.Base, e.Tries)
}

var errSeedTimedOut = localized.NewSentinel(clitext.HostFaultSeedTimedOut, "the session seeding timed out")

type seedTimedOutError struct {
	messages *hostMessages
	Session  string
}

func (e *seedTimedOutError) Error() string {
	if e == nil {
		return nilErrorText
	}
	return e.render(e.messages, i18n.English)
}

func (e *seedTimedOutError) render(messages *hostMessages, lang i18n.Language) string {
	return messages.text(lang, msgCoordinationSeedTimedOut, map[string]any{nameParam: e.Session})
}

func (e *seedTimedOutError) Unwrap() error {
	return errSeedTimedOut
}

type orphanedSessionError struct {
	messages *hostMessages
	Session  string
	seed     error
	rollback error
}

func (e *orphanedSessionError) Error() string {
	if e == nil {
		return nilErrorText
	}
	return e.render(e.messages, i18n.English)
}

func (e *orphanedSessionError) Unwrap() []error {
	if e == nil {
		return nil
	}
	return []error{e.seed, e.rollback}
}

func (e *orphanedSessionError) render(messages *hostMessages, lang i18n.Language) string {
	return messages.text(lang, msgCoordinationOrphaned, map[string]any{nameParam: e.Session, detailParam: e.rollback})
}

type orphanReportError struct {
	messages *hostMessages
	Session  string
}

func (e *orphanReportError) Error() string {
	if e == nil {
		return nilErrorText
	}
	return e.render(e.messages, i18n.English)
}

func (e *orphanReportError) render(messages *hostMessages, lang i18n.Language) string {
	return messages.text(lang, msgCoordinationOrphanReportRefused, map[string]any{nameParam: e.Session})
}

type noParentError struct {
	Session string
}

func (e *noParentError) Error() string {
	return fmt.Sprintf("session %q has no parent; nothing to deliver", e.Session)
}

type deliveryTimeoutError struct {
	Role string
	Name string
}

func (e *deliveryTimeoutError) Error() string {
	return fmt.Sprintf("delivery to %s %q timed out", e.Role, e.Name)
}

type notAWorkerError struct {
	Worker string
	Lead   string
}

func (e *notAWorkerError) Error() string {
	return fmt.Sprintf("%q is not a worker of %q", e.Worker, e.Lead)
}

type sealBelowCohortError struct {
	Expected int
	Cohort   int
}

func (e *sealBelowCohortError) Error() string {
	return fmt.Sprintf("expected %d below current cohort size %d", e.Expected, e.Cohort)
}

// IsNoGateway reports whether err says that no gateway could be built.
func IsNoGateway(err error) bool {
	if errors.Is(err, errNoGatewayPlugin) {
		return true
	}
	_, ok := errors.AsType[*noGatewayError](err)
	return ok
}
