// Package localized renders failures and sentinels from catalog keys in the language of the person who reads them.
package localized

import (
	"github.com/Herrscherd/herrscher-contracts/i18n"
)

// Key names one message of a catalog.
type Key string

// Params carries the named arguments of a message.
type Params = map[string]any

// Keyed is a failure whose message is a catalog key with its params, rendered in the language of the person who reads it.
type Keyed interface {
	error
	MessageKey() Key
	MessageParams() Params
}

// Renderer renders the message of key in lang with params.
type Renderer interface {
	Text(lang i18n.Language, key Key, params Params) (string, error)
}

// SentinelError is a comparable error whose English text is paired with the catalog key that renders it in other languages.
type SentinelError struct {
	key  Key
	text string
}

// NewSentinel returns the sentinel that reads as text in English and renders through key.
func NewSentinel(key Key, text string) SentinelError {
	return SentinelError{key: key, text: text}
}

// Error returns the English text of the sentinel.
func (s SentinelError) Error() string {
	return s.text
}

// Key returns the catalog key of the sentinel.
func (s SentinelError) Key() Key {
	return s.key
}

// Error is a failure rendered from its catalog key and parameters, and it keeps the cause it wraps.
type Error struct {
	renderer Renderer
	lang     i18n.Language
	key      Key
	params   Params
	cause    error
	detail   func(lang i18n.Language) string
}

// Wrap returns the failure that reads as key rendered in lang with params, and that wraps cause.
func Wrap(renderer Renderer, lang i18n.Language, cause error, key Key, params Params) *Error {
	return &Error{renderer: renderer, lang: lang, key: key, params: params, cause: cause}
}

// WrapDetailed returns the failure that reads as key rendered in lang with params, followed by the detail that lang renders for cause, and that wraps cause.
func WrapDetailed(renderer Renderer, lang i18n.Language, cause error, key Key, params Params, detail func(lang i18n.Language) string) *Error {
	return &Error{renderer: renderer, lang: lang, key: key, params: params, cause: cause, detail: detail}
}

// Error returns the failure rendered in the language it was wrapped in.
func (e *Error) Error() string {
	if e == nil {
		return "<nil>"
	}
	text, err := e.Render(e.lang)
	if err != nil {
		return err.Error()
	}
	return text
}

// Unwrap returns the cause of the failure.
func (e *Error) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.cause
}

// Render returns the failure rendered in lang.
func (e *Error) Render(lang i18n.Language) (string, error) {
	text, err := e.renderer.Text(lang, e.key, e.params)
	if err != nil || e.detail == nil {
		return text, err
	}
	return text + e.detail(lang), nil
}

// Key returns the catalog key of the failure.
func (e *Error) Key() Key {
	return e.key
}

// Params returns the parameters that fill the message of the failure.
func (e *Error) Params() Params {
	return e.params
}

// Sentinels returns the sentinels that err wraps, outermost first.
func Sentinels(err error) []SentinelError {
	var found []SentinelError
	collect(err, &found)
	return found
}

func collect(err error, found *[]SentinelError) {
	switch node := any(err).(type) {
	case nil:
		return
	case SentinelError:
		*found = append(*found, node)
	case interface{ Unwrap() error }:
		collect(node.Unwrap(), found)
	case interface{ Unwrap() []error }:
		for _, branch := range node.Unwrap() {
			collect(branch, found)
		}
	}
}

// CauseError is a cause whose English sentence only developers and logs read, since a person reads the catalog text of the key that wraps it.
type CauseError string

// Error returns the English sentence of the cause.
func (c CauseError) Error() string {
	return string(c)
}
