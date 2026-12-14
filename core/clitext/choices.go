package clitext

import (
	"strings"

	"github.com/Herrscherd/herrscher-contracts/i18n"
)

// Choices is a closed set of values a message lists as alternatives, such as the values an option takes.
type Choices []string

// Enumeration is a set of words a message lists together, such as the parts of a view.
type Enumeration []string

type joinWords struct {
	between string
	last    string
}

func alternativesIn(lang i18n.Language) joinWords {
	if lang == i18n.French {
		return joinWords{between: ", ", last: " ou "}
	}
	return joinWords{between: ", ", last: " or "}
}

func enumerationIn(lang i18n.Language) joinWords {
	if lang == i18n.French {
		return joinWords{between: ", ", last: " et "}
	}
	return joinWords{between: ", ", last: " and "}
}

// Text lists the alternatives in lang, as "a, b or c" in English and "a, b ou c" in French.
func (c Choices) Text(lang i18n.Language) string {
	return joinItems(alternativesIn(lang), c)
}

// Text lists the words in lang, as "a, b and c" in English and "a, b et c" in French.
func (e Enumeration) Text(lang i18n.Language) string {
	return joinItems(enumerationIn(lang), e)
}

// Pipes writes the words of a command line syntax one after another, separated by "|", as in "install|status".
func Pipes(words []string) string {
	return strings.Join(words, "|")
}

func joinItems(words joinWords, items []string) string {
	switch len(items) {
	case 0:
		return ""
	case 1:
		return items[0]
	}
	head := strings.Join(items[:len(items)-1], words.between)
	return head + words.last + items[len(items)-1]
}

func resolveLists(lang i18n.Language, params Params) Params {
	resolved := make(Params, len(params))
	for name, value := range params {
		switch list := value.(type) {
		case Choices:
			resolved[name] = list.Text(lang)
		case Enumeration:
			resolved[name] = list.Text(lang)
		default:
			resolved[name] = value
		}
	}
	return resolved
}
