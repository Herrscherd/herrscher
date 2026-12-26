package lifecycle

import (
	"fmt"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

var (
	// ErrBranchShared is returned when a branch is requested for a shared session, which has no worktree of its own.
	ErrBranchShared = localized.CauseError("a branch cannot be created for a shared session")
	// ErrSessionLimit is returned when creating a session would exceed the maximum number of sessions.
	ErrSessionLimit = localized.CauseError("session limit reached: close a session before creating another")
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

type refusalError struct {
	cause  error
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

func (e *refusalError) Unwrap() error {
	return e.cause
}

func refused(reason error, key clitext.Key, params clitext.Params) error {
	return &refusalError{cause: reason, key: key, params: params}
}

func failed(cause error, key clitext.Key, params clitext.Params) error {
	return &refusalError{cause: cause, shown: cause, key: key, params: params}
}

func notSaved(cause error) error {
	return failed(cause, clitext.HostErrPersist, clitext.Params{})
}
