package worktree

import (
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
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
	return text + f.messages.CauseDetail(lang, f.Cause)
}

// Phrase renders the failure in lang through messages.
func (f FailureError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return NewFailure(messages, f.Key, f.Params, f.Cause).Text(lang)
}
