package workplace

import (
	"errors"
	"fmt"
	"strconv"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

var (
	// ErrCloneUnsupported is returned when a clone is requested on a host that cannot clone.
	ErrCloneUnsupported = localized.CauseError("clone is not supported on this host: create the project locally first, then create the session with --host")
	// ErrTaken is returned when the folder of a session is still the folder of another one.
	ErrTaken = localized.CauseError("the session folder is still the folder of another session")
	// ErrShared is returned when the folder of a session to close is also the recorded folder of another session.
	ErrShared = localized.CauseError("the session folder is also the folder of another session")
	// ErrBranchNeedsProject is returned when a branch is requested for a session without a project, which runs in a scratch folder.
	ErrBranchNeedsProject = localized.CauseError("a branch needs a project: a session without one runs in a scratch folder with no repository to branch from")
	// ErrWorktreeRemote is returned when an existing worktree is asked on another host, which cannot be taken over yet.
	ErrWorktreeRemote = localized.CauseError("an existing worktree cannot be taken over on another host")
	// ErrWorktreeNeedsProject is returned when an existing worktree is asked for a session without a project.
	ErrWorktreeNeedsProject = localized.CauseError("an existing worktree needs a project: a session without one runs in a scratch folder")
)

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

// ProjectNameError reports a word that cannot name a project.
type ProjectNameError struct {
	Name string
}

func (e *ProjectNameError) Error() string {
	return fmt.Sprintf("%q cannot name a project", e.Name)
}

// RepositoryAloneError reports a repository asked without the project it belongs to.
type RepositoryAloneError struct {
	Repository string
}

func (e *RepositoryAloneError) Error() string {
	return fmt.Sprintf("repository %q was asked without its project", e.Repository)
}

// DirtyError reports a working copy kept because it holds work that is recorded nowhere else.
type DirtyError struct {
	Session string
	Branch  string
	Cause   error
}

func (e *DirtyError) Error() string {
	return fmt.Sprintf("%v; commit, or close with force:true to discard (branch %s is kept)", e.Cause, e.Branch)
}

// Phrase writes the refusal and names the branch left in place with the working copy.
func (e *DirtyError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	refused := clitext.RenderNotice(lang, e.Notice())
	if e.Branch == "" {
		return refused
	}
	return refused + "\n" + messages.For(lang).Text(clitext.SessionCloseBranchKept, clitext.Params{clitext.ParamBranch: e.Branch})
}

func (e *DirtyError) Unwrap() error {
	return e.Cause
}

// Notice returns the notice that renders DirtyError in the caller's language.
func (e *DirtyError) Notice() contracts.Notice {
	return contracts.Notice{Code: contracts.CodeSessionCloseDirty, Args: []contracts.Arg{contracts.Text("Name", e.Session)}}
}

type refusalError struct {
	cause  error
	key    clitext.Key
	params clitext.Params
	detail bool
}

func (e *refusalError) Error() string {
	return e.Phrase(clitext.NewMessages(), i18n.English)
}

func (e *refusalError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	if e.detail {
		return messages.CausedText(lang, e.cause, e.key, e.params)
	}
	return messages.For(lang).Text(e.key, e.params)
}

func (e *refusalError) Unwrap() error {
	return e.cause
}

func refused(reason error, key clitext.Key, params clitext.Params) error {
	return &refusalError{cause: reason, key: key, params: params}
}

func failed(cause error, key clitext.Key, params clitext.Params) error {
	return &refusalError{cause: cause, key: key, params: params, detail: true}
}

func copyFailed(cause error) error {
	return failed(cause, clitext.HostErrWorktree, clitext.Params{})
}

func notResumable(cause error, path string) error {
	if !errors.Is(cause, ErrNotResumable) {
		return copyFailed(cause)
	}
	return refused(cause, clitext.SessionCreateWorktreeNotFree, clitext.Params{clitext.ParamPath: strconv.Quote(path)})
}

func busy(session, path string) error {
	return refused(ErrTaken, clitext.HostErrWorkspaceBusy, clitext.Params{clitext.ParamName: strconv.Quote(session), clitext.ParamPath: strconv.Quote(path)})
}
