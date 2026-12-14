package worktree

import (
	"errors"
	"strings"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

// FailureError is an error a person reads. Its message is a key of the catalog and
// its params, so the presentation layer renders it in the language of the
// session it concerns. An error among the params is rendered the same way.
type FailureError struct {
	Key      clitext.Key
	Params   clitext.Params
	Cause    error
	messages *clitext.Messages
}

// NewFailure builds a FailureError whose text is rendered through messages.
func NewFailure(messages *clitext.Messages, key clitext.Key, params clitext.Params, cause error) FailureError {
	return FailureError{Key: key, Params: params, Cause: cause, messages: messages}
}

// WithKey returns the failure with its text taken from key, keeping its params and cause.
func (f FailureError) WithKey(key clitext.Key) FailureError {
	f.Key = key
	return f
}

func (f FailureError) Error() string { return f.Text(i18n.English) }

func (f FailureError) Unwrap() error { return f.Cause }

// Text renders the failure in lang. A key the catalog cannot render shows as the key.
func (f FailureError) Text(lang i18n.Language) string {
	params := make(clitext.Params, len(f.Params))
	for name, value := range f.Params {
		params[name] = f.renderParam(lang, value)
	}
	text, err := f.messages.Text(lang, f.Key, params)
	if err != nil {
		return string(f.Key)
	}
	if f.Cause == nil {
		return text
	}
	return text + f.messages.CauseDetail(lang, f.causeIn(lang))
}

func (f FailureError) causeIn(lang i18n.Language) error {
	if failure, found := errors.AsType[FailureError](f.Cause); found {
		return localized.CauseError(failure.Text(lang))
	}
	if _, local, isGitRefusal := f.messages.GitRefusal(lang, f.Cause); isGitRefusal {
		return localized.CauseError(local)
	}
	return f.Cause
}

func (f FailureError) renderParam(lang i18n.Language, value any) any {
	err, isError := value.(error)
	if !isError {
		return value
	}
	var failure FailureError
	if errors.As(err, &failure) {
		return strings.Replace(err.Error(), failure.Error(), failure.Text(lang), 1)
	}
	if _, local, isGitRefusal := f.messages.GitRefusal(lang, err); isGitRefusal {
		return local
	}
	return err.Error()
}
