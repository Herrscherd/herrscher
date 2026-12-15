package worktree

import (
	"errors"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

// FailureError is an error a person reads. Its message is a key of the catalog and
// its params, followed by its cause, which is rendered in the language of the
// session it concerns. A cause that joins several errors is rendered as a list.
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
	text, err := f.messages.Text(lang, f.Key, f.Params)
	if err != nil {
		return string(f.Key)
	}
	if f.Cause == nil {
		return text
	}
	return text + f.messages.CauseDetail(lang, f.causeIn(lang))
}

func (f FailureError) causeIn(lang i18n.Language) error {
	joined, several := f.Cause.(interface{ Unwrap() []error })
	if !several {
		return f.partIn(lang, f.Cause)
	}
	parts := make([]error, 0, len(joined.Unwrap()))
	for _, part := range joined.Unwrap() {
		parts = append(parts, f.partIn(lang, part))
	}
	return errors.Join(parts...)
}

func (f FailureError) partIn(lang i18n.Language, cause error) error {
	if failure, found := errors.AsType[FailureError](cause); found {
		return localized.CauseError(failure.Text(lang))
	}
	if _, local, isGitRefusal := f.messages.GitRefusal(lang, cause); isGitRefusal {
		return localized.CauseError(local)
	}
	return cause
}
