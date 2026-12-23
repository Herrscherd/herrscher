package manager

import (
	"errors"
	"fmt"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/localized"
)

var (
	// ErrCloneUnsupported is returned when a clone is requested on a host that cannot clone.
	ErrCloneUnsupported = localized.CauseError("clone is not supported on this host: create the project locally first, then create the session with --host")
	// ErrMCPBusy is returned when another MCP change keeps the MCP slot until the operation deadline.
	ErrMCPBusy = localized.NewSentinel(clitext.HostErrMCPBusy, "another MCP change is still running: wait for it to finish, then run the command again")
	// ErrWorkspaceTaken is returned when a new session's folder is still the recorded folder of another session.
	ErrWorkspaceTaken = localized.CauseError("the session folder is still the folder of another session")
	// ErrWorkspaceShared is returned when the folder of a session to close is also the recorded folder of another session.
	ErrWorkspaceShared = localized.CauseError("the session folder is also the folder of another session")
	// ErrConflictingChannel is returned when channel-id and under are both given.
	ErrConflictingChannel = localized.NewSentinel(clitext.HostErrConflictingChannel, "pass either channel-id or under, not both: one adopts a conversation that exists, the other creates one")
	// ErrConflictingPlacement is returned when terminal-only and under are both given.
	ErrConflictingPlacement = localized.NewSentinel(clitext.HostErrConflictingPlacement, "terminal-only and under contradict each other: one keeps the session in the terminal, the other puts it in a gateway container")
	// ErrExplicitCmdRefused is returned when a session names a cmd under the gateway-only route policy.
	ErrExplicitCmdRefused = &sentinelError{text: "an explicit cmd is refused under the gateway-only route policy: it bypasses the model catalog; select a model instead", code: contracts.CodeExplicitCmdRefused}
	// ErrNoChannelAdmin is returned when a home is set while no running gateway manages channels.
	ErrNoChannelAdmin = localized.NewSentinel(clitext.HostErrNoChannelAdmin, "no running gateway manages channels")
	// ErrSalonNotText is returned when a gateway salon is a category or a forum, which cannot hold a conversation.
	ErrSalonNotText = localized.NewSentinel(clitext.HostErrSalonNotText, "this channel cannot receive messages, pick a text channel")
	// ErrMissingChannel is returned when a command omits the channel it targets.
	ErrMissingChannel = localized.NewSentinel(clitext.HostErrMissingChannel, "missing channel")
	// ErrMissingName is returned when a command omits the session name.
	ErrMissingName = localized.NewSentinel(clitext.HostErrMissingName, "missing name")
	// ErrMissingNewName is returned when a rename omits the new name.
	ErrMissingNewName = localized.NewSentinel(clitext.HostErrMissingNewName, "missing new name")
	// ErrVendorNotInstalled is returned when a switch names a provider this host does not have.
	ErrVendorNotInstalled = localized.NewSentinel(clitext.HostFaultVendorNotInstalled, "the provider is not installed on this host: install its backend first")
	// ErrSwitchSameRuntime is returned when a switch names the provider and command the session already runs.
	ErrSwitchSameRuntime = localized.NewSentinel(clitext.HostFaultSwitchSameRuntime, "the session already runs on this provider with this command: name another provider or another command to switch it")
	// ErrSessionInTurn is returned when a session must change runtime while one of its turns is running.
	ErrSessionInTurn = localized.NewSentinel(clitext.HostFaultSessionTurn, "the session is in a turn: wait for it to finish, then retry")
	// ErrAgentHasTokens is returned when an agent still has a bot token on a gateway and so cannot be renamed or deleted.
	ErrAgentHasTokens = localized.CauseError("agent has bot tokens")
	// ErrSessionCloseUnsaved is returned when a session was stopped to be closed but its removal could not be saved to the state file.
	ErrSessionCloseUnsaved = localized.CauseError("the session is stopped and still listed, because its removal was not saved")
	// ErrSessionWorkdirGone is returned when a session whose folder no longer exists is resumed.
	ErrSessionWorkdirGone = localized.CauseError("the session folder no longer exists")
	// ErrAgentMCPRemoved is returned when agent create is given the --mcp parameter, which the MCP registry replaced.
	ErrAgentMCPRemoved = localized.NewSentinel(clitext.HostErrAgentMCPRemoved, "agent create no longer takes --mcp")
	// ErrMissingPath is returned when a command omits the path it operates on.
	ErrMissingPath = localized.NewSentinel(clitext.HostErrMissingPath, "missing path")
	// ErrMissingSoul is returned when an agent is created without a soul.
	ErrMissingSoul = localized.NewSentinel(clitext.HostErrMissingSoul, "missing soul")
	// ErrMissingTo is returned when a rename omits the new name.
	ErrMissingTo = localized.NewSentinel(clitext.HostErrMissingTo, "missing to")
	// ErrModelRequired is returned when a session under the gateway-only route policy names no model.
	ErrModelRequired = &sentinelError{text: "a model is required under the gateway-only route policy: without one the session would spawn on this machine's own vendor login", code: contracts.CodeModelRequired}
	// ErrNoHostRegistered is returned when a remote host is requested but none is registered.
	ErrNoHostRegistered = &sentinelError{text: "no host is registered", code: contracts.CodeNoHostRegistered, key: clitext.HostErrNoHostRegistered}
	// ErrServiceControlUnavailable is returned when the host cannot control its own service.
	ErrServiceControlUnavailable = &sentinelError{text: "service control unavailable", code: contracts.CodeServiceControlUnavailable}
	// ErrSessionLimit is returned when creating a session would exceed the maximum number of sessions.
	ErrSessionLimit = localized.CauseError("session limit reached: close a session before creating another")
)

// ChannelKindError reports a channel whose kind does not fit the requested placement.
type ChannelKindError struct {
	Channel string
	Kind    string
	Home    bool
}

func (e *ChannelKindError) Error() string {
	text := fmt.Sprintf("channel %s is %q: %s must be %s", e.Channel, e.Kind, e.placement(), homeKindsThatCanBeHome().Text(i18n.English))
	if e.Home {
		return text
	}
	return text + " (to run in an existing conversation, pass channel-id)"
}

func (e *ChannelKindError) placement() string {
	if e.Home {
		return "home"
	}
	return "under"
}

func homeKindsThatCanBeHome() clitext.Choices {
	var kinds clitext.Choices
	for _, kind := range state.HomeKinds() {
		if state.KindOfHome(kind).CanBeHome() {
			kinds = append(kinds, kind)
		}
	}
	return kinds
}

// Notice returns the notice that renders ChannelKindError in the caller's language.
func (e *ChannelKindError) Notice() contracts.Notice {
	code := contracts.CodeChannelKindUnder
	if e.Home {
		code = contracts.CodeChannelKindHome
	}
	return contracts.Notice{Code: code, Args: []contracts.Arg{contracts.Ref("Channel", e.Channel), contracts.Text("Kind", e.Kind), contracts.List("Kinds", homeKindsThatCanBeHome())}}
}

// InvalidValueError reports a command argument whose value is malformed or out of range.
type InvalidValueError struct {
	Field string
	Value string
	Hint  string
}

func (e *InvalidValueError) Error() string {
	if e.Hint == "" {
		return fmt.Sprintf("invalid %s %q", e.Field, e.Value)
	}
	return fmt.Sprintf("invalid %s %q: %s", e.Field, e.Value, e.Hint)
}

// Notice returns the notice that renders InvalidValueError in the caller's language.
func (e *InvalidValueError) Notice() contracts.Notice {
	args := []contracts.Arg{contracts.Text("Field", e.Field), contracts.Text("Value", e.Value)}
	if e.Hint == "" {
		return contracts.Notice{Code: contracts.CodeInvalidValue, Args: args}
	}
	return contracts.Notice{Code: contracts.CodeInvalidValueHint, Args: append(args, contracts.Text("Hint", e.Hint))}
}

// SessionNotFoundError reports a reference to a session that does not exist.
type SessionNotFoundError struct {
	Name string
}

func (e *SessionNotFoundError) Error() string {
	return fmt.Sprintf("session %q not found", e.Name)
}

// SessionExistsError reports an attempt to create a session whose name is already taken.
type SessionExistsError struct {
	Name string
}

func (e *SessionExistsError) Error() string {
	return fmt.Sprintf("session %q already exists", e.Name)
}

// SharedAgentError reports an agent requested for a session that runs in the main checkout.
type SharedAgentError struct {
	Agent string
}

func (e *SharedAgentError) Error() string {
	return fmt.Sprintf("session create with agent %q cannot be shared: an agent needs a place of its own, and shared:true runs in the main checkout", e.Agent)
}

// Notice returns the notice that renders SharedAgentError in the caller's language.
func (e *SharedAgentError) Notice() contracts.Notice {
	return contracts.Notice{Code: contracts.CodeSharedAgent, Args: []contracts.Arg{contracts.Text("Agent", e.Agent)}}
}

// UnknownAgentError reports a reference to an agent that is not registered.
type UnknownAgentError struct {
	Name string
}

func (e *UnknownAgentError) Error() string {
	return fmt.Sprintf("unknown agent %q: create it with `agent create %s`", e.Name, e.Name)
}

// UnknownApprovalModeError reports an approval mode name that is not one of approval.Modes().
type UnknownApprovalModeError struct {
	Mode string
}

func (e *UnknownApprovalModeError) Error() string {
	return fmt.Sprintf("unknown approval mode %q: %s", e.Mode, clitext.Choices(approval.ModeNames()).Text(i18n.English))
}

// Notice returns the notice that renders UnknownApprovalModeError in the caller's language.
func (e *UnknownApprovalModeError) Notice() contracts.Notice {
	return contracts.Notice{Code: contracts.CodeUnknownApprovalMode, Args: []contracts.Arg{contracts.Text("Mode", e.Mode), contracts.List("Modes", approval.ModeNames())}}
}

// UnsupportedHomeTypeError reports a home channel kind the manager cannot open sessions in.
type UnsupportedHomeTypeError struct {
	Type string
}

func (e *UnsupportedHomeTypeError) Error() string {
	return fmt.Sprintf("home type %q unsupported", e.Type)
}

// Notice returns the notice that renders UnsupportedHomeTypeError in the caller's language.
func (e *UnsupportedHomeTypeError) Notice() contracts.Notice {
	return contracts.Notice{Code: contracts.CodeUnsupportedHomeType, Args: []contracts.Arg{contracts.Text("Type", e.Type)}}
}

// SessionLimitError reports that creating a session would exceed the maximum number of sessions.
type SessionLimitError struct {
	Max      int
	messages *clitext.Messages
}

// NewSessionLimitError builds a SessionLimitError whose text is rendered through messages.
func NewSessionLimitError(messages *clitext.Messages, limit int) *SessionLimitError {
	return &SessionLimitError{Max: limit, messages: messages}
}

func (e *SessionLimitError) Error() string {
	text, err := e.messages.Text(i18n.English, clitext.HostErrSessionLimit, clitext.Params{clitext.ParamCount: e.Max})
	if err != nil {
		return ErrSessionLimit.Error()
	}
	return text
}

func (e *SessionLimitError) Unwrap() error {
	return ErrSessionLimit
}

// Notice returns the notice that renders SessionLimitError in the caller's language.
func (e *SessionLimitError) Notice() contracts.Notice {
	return contracts.Notice{Code: contracts.CodeSessionLimit, Args: []contracts.Arg{contracts.Count(e.Max)}}
}

type failureError struct {
	failure  *localized.Error
	lang     i18n.Language
	fallback string
}

func (e failureError) Error() string {
	return e.renderedIn(i18n.English)
}

func (e failureError) Unwrap() error {
	return e.failure
}

func (e failureError) Text() string {
	return e.renderedIn(e.lang)
}

func (e failureError) renderedIn(lang i18n.Language) string {
	text, err := e.failure.Render(lang)
	if err == nil {
		return text
	}
	if e.fallback != "" {
		return e.fallback
	}
	return err.Error()
}

func (e failureError) Notice() contracts.Notice {
	return contracts.Notice{Code: contracts.CodeUnexpected, Args: []contracts.Arg{contracts.Text("Detail", e.Text())}}
}

func wrapFailure(messages *clitext.Messages, lang i18n.Language, key clitext.Key, params clitext.Params, causes ...error) error {
	return failureError{failure: localized.Wrap(messages, lang, errors.Join(causes...), key, params), lang: lang}
}

func (h *Handler) failure(key clitext.Key, params clitext.Params, causes ...error) error {
	return wrapFailure(h.messages, h.currentLanguage(), key, params, causes...)
}

func (h *Handler) causedBy(key clitext.Key, params clitext.Params, cause error, causes ...error) error {
	return causedFailure("", h.messages, h.currentLanguage(), key, params, cause, causes...)
}

func (h *Handler) noHostRegistered(host string) error {
	return h.failure(ErrNoHostRegistered.key, clitext.Params{clitext.ParamHost: host}, ErrNoHostRegistered)
}

func (h *Handler) causeDetail(cause error) string {
	return h.messages.CauseDetail(h.currentLanguage(), cause)
}

func causedFailure(fallback string, messages *clitext.Messages, lang i18n.Language, key clitext.Key, params clitext.Params, cause error, causes ...error) error {
	all := append([]error{cause}, causes...)
	return failureError{failure: localized.WrapDetailed(messages, lang, errors.Join(all...), key, params, func(detailLang i18n.Language) string {
		return messages.CauseDetail(detailLang, cause)
	}), lang: lang, fallback: fallback}
}

func restartLostError(messages *clitext.Messages, lang i18n.Language, name string, restartErr, rollbackErr error) error {
	english := fmt.Sprintf("backend restart: %v; rollback failed, session %s out of service: %v", restartErr, name, rollbackErr)
	params := clitext.Params{clitext.ParamName: name}
	return causedFailure(english, messages, lang, clitext.SessionSwitchRestartLost, params, errors.Join(restartErr, rollbackErr))
}

func sessionCloseUnsavedError(messages *clitext.Messages, lang i18n.Language, name string, cause error) error {
	english := fmt.Sprintf("session %s is stopped and still listed: its removal was not saved (%v)", name, cause)
	params := clitext.Params{clitext.ParamName: name}
	return causedFailure(english, messages, lang, clitext.SessionCloseUnsaved, params, cause, ErrSessionCloseUnsaved)
}

func sessionWorkdirGoneError(messages *clitext.Messages, lang i18n.Language, name string) error {
	return wrapFailure(messages, lang, clitext.SessionWorkdirGone, clitext.Params{clitext.ParamName: name}, ErrSessionWorkdirGone)
}

func newDirtyWorktreeError(name, branch string, cause error) error {
	return &dirtyWorktreeError{name: name, branch: branch, cause: cause}
}

type dirtyWorktreeError struct {
	name   string
	branch string
	cause  error
}

func (e *dirtyWorktreeError) Error() string {
	return fmt.Sprintf("%v; commit, or close with force:true to discard (branch %s is kept)", e.cause, e.branch)
}

func (e *dirtyWorktreeError) KeptBranch() string {
	return e.branch
}

func (e *dirtyWorktreeError) Unwrap() error {
	return e.cause
}

func (e *dirtyWorktreeError) Notice() contracts.Notice {
	return contracts.Notice{Code: contracts.CodeSessionCloseDirty, Args: []contracts.Arg{contracts.Text("Name", e.name)}}
}

type sentinelError struct {
	text string
	code contracts.Code
	key  clitext.Key
}

func (e *sentinelError) Error() string {
	return e.text
}

func (e *sentinelError) Notice() contracts.Notice {
	return contracts.Notice{Code: e.code}
}

// Notice returns the shared notice naming the missing session.
func (e *SessionNotFoundError) Notice() contracts.Notice {
	return sessionNotice(contracts.CodeSessionNotFound, e.Name)
}

// Notice returns the shared notice naming the existing session.
func (e *SessionExistsError) Notice() contracts.Notice {
	return sessionNotice(contracts.CodeSessionExists, e.Name)
}

// Notice returns the shared notice naming the unknown agent.
func (e *UnknownAgentError) Notice() contracts.Notice {
	return sessionNotice(contracts.CodeUnknownAgent, e.Name)
}

func sessionNotice(code contracts.Code, name string) contracts.Notice {
	return contracts.Notice{Code: code, Args: []contracts.Arg{contracts.Text("Name", name)}}
}
