package clitext

import (
	"strings"

	"github.com/Herrscherd/herrscher-contracts/i18n"
)

// Choices is a closed set of values a message lists as alternatives.
type Choices []string

// Enumeration is a set of words a message lists together.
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

// Format renders the alternatives in the language of the message they fill.
func (c Choices) Format(lang i18n.Language) any {
	return c.Text(lang)
}

// Text lists the words in lang, as "a, b and c" in English and "a, b et c" in French.
func (e Enumeration) Text(lang i18n.Language) string {
	return joinItems(enumerationIn(lang), e)
}

// Format renders the words in the language of the message they fill.
func (e Enumeration) Format(lang i18n.Language) any {
	return e.Text(lang)
}

// Pipes writes the words of a command line syntax one after another, separated by "|".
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
