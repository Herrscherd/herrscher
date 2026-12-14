package localized

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/language"
)

// ErrUndeclaredKey reports a key that the catalog does not declare.
var ErrUndeclaredKey = errors.New("localized: message key not declared")

// ErrParamsMismatch reports params that differ from the ones the key declares.
var ErrParamsMismatch = errors.New("localized: message params do not match the key")

// ErrLocales reports a locale file that cannot be read.
var ErrLocales = errors.New("localized: locales")

// Formatter is a parameter that renders itself in the language of the message it fills.
type Formatter interface {
	Format(lang i18n.Language) any
}

// Declarations returns the params key declares, and whether key is declared at all.
// A key that is not declared but exists in the catalog renders without a params check.
type Declarations func(key Key) (fields []string, declared bool)

// Catalogue is the message catalogue of one package, checked against the params each key declares.
type Catalogue struct {
	cat      *i18n.Catalog
	declared Declarations
	err      error
}

// NewCatalogue returns the catalogue that renders from cat and checks params with declared.
func NewCatalogue(cat *i18n.Catalog, declared Declarations) Catalogue {
	if declared == nil {
		declared = func(Key) ([]string, bool) { return nil, false }
	}
	return Catalogue{cat: cat, declared: declared}
}

// LoadCatalogue builds the catalogue of the locales directory of fsys, checking params with fields.
func LoadCatalogue(fsys fs.FS, fields func(Key) []string) Catalogue {
	cat, err := language.LoadCatalog(nil, fsys)
	if err != nil {
		return Broken(fmt.Errorf("%w: %w", ErrLocales, err))
	}
	return NewCatalogue(cat, func(key Key) ([]string, bool) { return fields(key), cat.Has(string(key)) })
}

// Broken returns a catalogue whose every lookup fails with err.
func Broken(err error) Catalogue {
	return Catalogue{err: err}
}

// Text renders key in lang with params, or reports why the catalogue cannot.
func (c Catalogue) Text(lang i18n.Language, key Key, params Params) (string, error) {
	if c.err != nil {
		return "", c.err
	}
	if c.cat == nil {
		return "", ErrLocales
	}
	fields, declared := c.declared(key)
	if !declared {
		if !c.cat.Has(string(key)) {
			return "", fmt.Errorf("%q: %w", key, ErrUndeclaredKey)
		}
		return c.cat.Message(lang, string(key), formatted(lang, params))
	}
	if !namesExactly(fields, params) {
		detail := ParamsError{key: key, declared: fields, given: slices.Sorted(maps.Keys(params))}
		return "", fmt.Errorf("%w: %w", ErrParamsMismatch, detail)
	}
	return c.cat.Message(lang, string(key), formatted(lang, params))
}

// Err returns the failure that broke the catalogue, or nil.
func (c Catalogue) Err() error {
	return c.err
}

// For returns a translator that renders every message in lang.
func (c Catalogue) For(lang i18n.Language) *Translator {
	return &Translator{lang: lang, cat: c, err: c.err}
}

// Translator renders messages in one language and keeps the first failure.
type Translator struct {
	lang i18n.Language
	cat  Catalogue
	err  error
}

// Lang returns the language the translator renders in.
func (t *Translator) Lang() i18n.Language {
	return t.lang
}

// Text renders key with params, or returns the key itself and keeps the failure.
func (t *Translator) Text(key Key, params Params) string {
	text, err := t.Render(key, params)
	if err != nil {
		if t.err == nil {
			t.err = err
		}
		return string(key)
	}
	return text
}

// Render renders key with params and returns its failure instead of keeping it.
func (t *Translator) Render(key Key, params Params) (string, error) {
	return t.cat.Text(t.lang, key, params)
}

// Err returns the first failure of a render, or nil.
func (t *Translator) Err() error {
	return t.err
}

// ParamsError reports a call whose params do not match the key declaration.
type ParamsError struct {
	key      Key
	declared []string
	given    []string
}

// Key returns the key whose params did not match.
func (detail ParamsError) Key() Key {
	return detail.key
}

// Given returns the param names the call passed.
func (detail ParamsError) Given() []string {
	return detail.given
}

func (detail ParamsError) Error() string {
	return fmt.Sprintf("%q takes %v, given %v", detail.key, detail.declared, detail.given)
}

func namesExactly(fields []string, params Params) bool {
	if len(fields) != len(params) {
		return false
	}
	for name := range params {
		if !slices.Contains(fields, name) {
			return false
		}
	}
	return true
}

func formatted(lang i18n.Language, params Params) Params {
	out := make(Params, len(params))
	for name, value := range params {
		if formatter, ok := value.(Formatter); ok {
			out[name] = formatter.Format(lang)
			continue
		}
		out[name] = value
	}
	return out
}
