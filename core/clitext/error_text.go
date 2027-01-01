package clitext

import (
	"errors"
	"fmt"
	"strings"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/localized"
)

const nilErrorText = "<nil>"

// PhraseError is an error that writes its own sentence in the language of the person who reads it, from the messages it is given.
type PhraseError interface {
	error
	Phrase(messages *Messages, lang i18n.Language) string
}

// ErrorText returns the whole text of err in lang, and whether any error in its chain has a translation.
// The words that a wrapper adds around a translated error stay in place.
func (m *Messages) ErrorText(lang i18n.Language, err error) (string, bool) {
	if err == nil {
		return "", false
	}
	text := fmt.Sprint(err)
	if text == nilErrorText {
		return text, false
	}
	if own, found := m.ownText(lang, err); found {
		return own, true
	}
	return m.branchesText(lang, text, branchesOf(err))
}

func (m *Messages) ownText(lang i18n.Language, err error) (string, bool) {
	switch typed := any(err).(type) {
	case *localized.Error:
		text, renderErr := typed.Render(lang)
		return text, renderErr == nil
	case localized.SentinelError:
		text, renderErr := m.Text(lang, typed.Key(), nil)
		return text, renderErr == nil
	case PhraseError:
		return typed.Phrase(m, lang), true
	case localized.Keyed:
		text, renderErr := m.Text(lang, typed.MessageKey(), typed.MessageParams())
		return text, renderErr == nil
	}
	return m.gitRefusalText(lang, err)
}

func (m *Messages) branchesText(lang i18n.Language, text string, branches []error) (string, bool) {
	translated := false
	var written strings.Builder
	rest := text
	for _, branch := range branches {
		local, found := m.ErrorText(lang, branch)
		if !found {
			continue
		}
		original := fmt.Sprint(branch)
		start := strings.Index(rest, original)
		if len(branches) == 1 {
			start = strings.LastIndex(rest, original)
		}
		if start < 0 {
			continue
		}
		translated = true
		written.WriteString(rest[:start])
		written.WriteString(local)
		rest = rest[start+len(original):]
	}
	written.WriteString(rest)
	return written.String(), translated
}

func branchesOf(err error) []error {
	if several, joined := err.(interface{ Unwrap() []error }); joined {
		return several.Unwrap()
	}
	if inner := errors.Unwrap(err); inner != nil {
		return []error{inner}
	}
	return nil
}

// JoinedBranches returns the errors that errors.Join put in err, and none when err has words of its own.
func JoinedBranches(err error) []error {
	several, joined := err.(interface{ Unwrap() []error })
	if !joined {
		return nil
	}
	branches := several.Unwrap()
	texts := make([]string, 0, len(branches))
	for _, branch := range branches {
		texts = append(texts, fmt.Sprint(branch))
	}
	if strings.Join(texts, "\n") != fmt.Sprint(err) {
		return nil
	}
	return branches
}
