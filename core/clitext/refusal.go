package clitext

import (
	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
)

// Refusal says why a command refuses: the sentence of Key with its Params, the Notice a client renders itself, and the Cause it wraps.
type Refusal struct {
	Key    Key
	Params Params
	Notice contracts.Notice
	Cause  error
}

// RefusalError is a refusal whose own text is English, that a client renders in the language of its reader from the notice or the phrase.
type RefusalError struct {
	messages *Messages
	refusal  Refusal
}

// Refuse returns the error of refusal, written from messages.
func Refuse(messages *Messages, refusal Refusal) *RefusalError {
	return &RefusalError{messages: messages, refusal: refusal}
}

// RefuseNamed returns the error of a refusal about name, whose sentence and notice both carry it as their name.
func RefuseNamed(messages *Messages, cause error, key Key, code contracts.Code, name string) *RefusalError {
	return Refuse(messages, Refusal{Key: key, Params: Params{ParamName: name}, Notice: NamedNotice(code, name), Cause: cause})
}

// NamedNotice returns the notice code about name.
func NamedNotice(code contracts.Code, name string) contracts.Notice {
	return contracts.Notice{Code: code, Args: []contracts.Arg{contracts.Text(ParamName, name)}}
}

func (e *RefusalError) Error() string {
	if e == nil {
		return nilErrorText
	}
	return e.Phrase(e.messages, i18n.English)
}

func (e *RefusalError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.refusal.Cause
}

// Notice returns the notice that renders the refusal in the language of its reader.
func (e *RefusalError) Notice() contracts.Notice {
	return e.refusal.Notice
}

// Phrase returns the sentence of the refusal in lang.
func (e *RefusalError) Phrase(messages *Messages, lang i18n.Language) string {
	return messages.For(lang).Text(e.refusal.Key, e.refusal.Params)
}
