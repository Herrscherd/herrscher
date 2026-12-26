package manager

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
	// ErrMissingName is returned when a command omits the session name.
	ErrMissingName = localized.NewSentinel(clitext.HostErrMissingName, "missing name")
	// ErrSessionInTurn is returned when a session must change runtime while one of its turns is running.
	ErrSessionInTurn = localized.NewSentinel(clitext.HostFaultSessionTurn, "the session is in a turn: wait for it to finish, then retry")
	// ErrSessionCloseUnsaved is returned when a session was stopped to be closed but its removal could not be saved to the state file.
	ErrSessionCloseUnsaved = localized.CauseError("the session is stopped and still listed, because its removal was not saved")
	// ErrSessionWorkdirGone is returned when a session whose folder no longer exists is resumed.
	ErrSessionWorkdirGone = localized.CauseError("the session folder no longer exists")
	// ErrMissingTo is returned when a rename omits the new name.
	ErrMissingTo = localized.NewSentinel(clitext.HostErrMissingTo, "missing to")
	// ErrSessionLimit is returned when creating a session would exceed the maximum number of sessions.
	ErrSessionLimit = localized.CauseError("session limit reached: close a session before creating another")
)

// SessionExistsError reports an attempt to create a session whose name is already taken.
type SessionExistsError struct {
	Name string
}

func (e *SessionExistsError) Error() string {
	return fmt.Sprintf("session %q already exists", e.Name)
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

func (h *Handler) causedBy(key clitext.Key, params clitext.Params, cause error) error {
	return causedFailure("", h.messages, h.currentLanguage(), key, params, cause)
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

// Notice returns the shared notice naming the existing session.
func (e *SessionExistsError) Notice() contracts.Notice {
	return sessionNotice(contracts.CodeSessionExists, e.Name)
}

func sessionNotice(code contracts.Code, name string) contracts.Notice {
	return contracts.Notice{Code: code, Args: []contracts.Arg{contracts.Text("Name", name)}}
}
