package lifecycle

import (
	"errors"
	"fmt"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

var (
	// ErrBranchShared is returned when a branch is requested for a shared session, which has no worktree of its own.
	ErrBranchShared = localized.CauseError("a branch cannot be created for a shared session")
	// ErrWorktreeConflict is returned when an existing worktree is asked together with a branch, a base, a shared or a cloned repository.
	ErrWorktreeConflict = localized.CauseError("an existing worktree cannot be combined with a branch, a base, a shared session or a clone")
	// ErrSessionLimit is returned when creating a session would exceed the maximum number of sessions.
	ErrSessionLimit = localized.CauseError("session limit reached: close a session before creating another")
	// ErrInTurn is returned when a change would restart a session in the middle of a turn.
	ErrInTurn = localized.NewSentinel(clitext.HostFaultSessionTurn, "the session is in a turn: wait for it to finish, then retry")
	// ErrCloseUnsaved is returned when a closed session is stopped and still listed.
	ErrCloseUnsaved = localized.CauseError("the session is stopped and still listed, because its removal was not saved")
	// ErrFolderGone is returned when a session is resumed and its folder no longer exists.
	ErrFolderGone = localized.CauseError("the session folder no longer exists")
	// ErrHasProject is returned when a project is opened for a session that already belongs to one.
	ErrHasProject = localized.CauseError("the session already belongs to a project")
	// ErrFileRefused is returned when a file the person wrote kept the folder of a session from being written.
	ErrFileRefused = localized.CauseError("a file of the person kept the session folder from being written")
	// ErrBackendUndeclared is returned when the backend of a session is not declared by any plugin.
	ErrBackendUndeclared = localized.CauseError("the backend of the session is not declared")
	// ErrRelaunchArchived is returned when a session is relaunched while it is archived.
	ErrRelaunchArchived = localized.CauseError("the session is archived: resume it before relaunching it")
	// ErrRelaunchNoAgent is returned when a session that runs no agent is relaunched, since it has no soul to deliver.
	ErrRelaunchNoAgent = localized.CauseError("the session runs no agent, so it has no soul to deliver")
	// ErrRelaunchNoFolder is returned when a session that works in the repository itself is relaunched, since no soul is written there.
	ErrRelaunchNoFolder = localized.CauseError("the session has no folder of its own, so no soul is delivered to it")
	// ErrRelaunchQueued is returned when a session is relaunched while turns wait in its queue.
	ErrRelaunchQueued = localized.CauseError("the session has turns waiting in its queue")
)

// ExistsError reports a session asked under a name that is already taken.
type ExistsError struct {
	Name string
}

func (e *ExistsError) Error() string {
	return fmt.Sprintf("session %q already exists", e.Name)
}

// Notice returns the shared notice naming the existing session.
func (e *ExistsError) Notice() contracts.Notice {
	return contracts.Notice{Code: contracts.CodeSessionExists, Args: []contracts.Arg{contracts.Text("Name", e.Name)}}
}

// LimitError reports a session asked when Max of them are already recorded.
type LimitError struct {
	Max int
}

func (e *LimitError) Error() string {
	return clitext.NewMessages().For(i18n.English).Text(clitext.HostErrSessionLimit, clitext.Params{clitext.ParamCount: e.Max})
}

func (e *LimitError) Unwrap() error {
	return ErrSessionLimit
}

// Notice returns the notice that renders LimitError in the caller's language.
func (e *LimitError) Notice() contracts.Notice {
	return contracts.Notice{Code: contracts.CodeSessionLimit, Args: []contracts.Arg{contracts.Count(e.Max)}}
}

// HasProjectError reports a project opened for a session that already belongs to one.
type HasProjectError struct {
	Session string
	Project string
}

func (e *HasProjectError) Error() string {
	return e.Phrase(clitext.NewMessages(), i18n.English)
}

// Phrase names the session and its project in the language of the caller.
func (e *HasProjectError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.For(lang).Text(clitext.SessionHasProject, clitext.Params{clitext.ParamName: e.Session, clitext.ParamProject: e.Project})
}

func (e *HasProjectError) Unwrap() error {
	return ErrHasProject
}

// MemoryProjectError reports a word that cannot name the project of a memory.
type MemoryProjectError struct {
	Name string
}

func (e *MemoryProjectError) Error() string {
	return fmt.Sprintf("%q cannot name the project of a memory", e.Name)
}

// AncestryError reports a session asked under Parent, which already descends from it.
type AncestryError struct {
	Session string
	Parent  string
}

func (e *AncestryError) Error() string {
	return fmt.Sprintf("session %q cannot descend from itself through %q", e.Session, e.Parent)
}

// NoChatError reports Gateways asked for a session whose home has no chat gateway.
type NoChatError struct {
	Gateways string
}

func (e *NoChatError) Error() string {
	return fmt.Sprintf("no chat gateway serves the home of the session, so it cannot take %q", e.Gateways)
}

type refusalError struct {
	causes []error
	shown  error
	key    clitext.Key
	params clitext.Params
}

func (e *refusalError) Error() string {
	return e.Phrase(clitext.NewMessages(), i18n.English)
}

func (e *refusalError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.CausedText(lang, e.shown, e.key, e.params)
}

func (e *refusalError) Unwrap() []error {
	return e.causes
}

func refused(reason error, key clitext.Key, params clitext.Params) error {
	return &refusalError{causes: []error{reason}, key: key, params: params}
}

func failed(cause error, key clitext.Key, params clitext.Params) error {
	return &refusalError{causes: []error{cause}, shown: cause, key: key, params: params}
}

func notSaved(cause error) error {
	return failed(cause, clitext.HostErrPersist, clitext.Params{})
}

// ErrGatewayCut is the reason a session is refused a gateway that is switched off.
var ErrGatewayCut = errors.New("gateway is switched off")
