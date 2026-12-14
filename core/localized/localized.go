package localized

import (
	"github.com/Herrscherd/herrscher-contracts/i18n"
)

// Key names one message of a catalog.
type Key string

// Params carries the named arguments of a message.
type Params = map[string]any

// Renderer renders the message of key in lang with params.
type Renderer interface {
	Text(lang i18n.Language, key Key, params Params) (string, error)
}

// Sentinel is a comparable error whose English text is paired with the catalog key that renders it in other languages.
type Sentinel struct {
	key  Key
	text string
}

// NewSentinel returns the sentinel that reads as text in English and renders through key.
func NewSentinel(key Key, text string) Sentinel {
	return Sentinel{key: key, text: text}
}

// Error returns the English text of the sentinel.
func (s Sentinel) Error() string {
	return s.text
}

// Key returns the catalog key of the sentinel.
func (s Sentinel) Key() Key {
	return s.key
}

// Error is a failure rendered from its catalog key and parameters, and it keeps the cause it wraps.
type Error struct {
	renderer Renderer
	lang     i18n.Language
	key      Key
	params   Params
	cause    error
}

// Wrap returns the failure that reads as key rendered in lang with params, and that wraps cause.
func Wrap(renderer Renderer, lang i18n.Language, cause error, key Key, params Params) *Error {
	return &Error{renderer: renderer, lang: lang, key: key, params: params, cause: cause}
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
	return e.renderer.Text(lang, e.key, e.params)
}

// Key returns the catalog key of the failure.
func (e *Error) Key() Key {
	return e.key
}

// Sentinels returns the sentinels that err wraps, outermost first.
func Sentinels(err error) []Sentinel {
	var found []Sentinel
	collect(err, &found)
	return found
}

func collect(err error, found *[]Sentinel) {
	if err == nil {
		return
	}
	if sentinel, isSentinel := err.(Sentinel); isSentinel {
		*found = append(*found, sentinel)
	}
	switch wrapped := err.(type) {
	case interface{ Unwrap() error }:
		collect(wrapped.Unwrap(), found)
	case interface{ Unwrap() []error }:
		for _, branch := range wrapped.Unwrap() {
			collect(branch, found)
		}
	}
}

// CauseError is a cause whose English sentence only developers and logs read, since a person reads the catalog text of the key that wraps it.
type CauseError string

func (c CauseError) Error() string {
	return string(c)
}
