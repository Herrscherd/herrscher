package clitext

import "strings"

// ExcerptRunes is the longest excerpt that a listing or a question shows of a text.
const ExcerptRunes = 200

// Excerpt puts text on one line, and cuts it after ExcerptRunes runes.
func Excerpt(text string) string {
	runes := []rune(strings.NewReplacer("\r", " ", "\n", " ").Replace(text))
	if len(runes) > ExcerptRunes {
		return string(runes[:ExcerptRunes]) + "…"
	}
	return string(runes)
}
