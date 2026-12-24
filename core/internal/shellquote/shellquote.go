// Package shellquote writes values a POSIX shell reads back as one literal word.
package shellquote

import "strings"

const plainChars = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789._/:=+-@"

// Quote returns s between single quotes, so a POSIX shell reads it as one word with nothing expanded.
func Quote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// Word returns text as it is when a POSIX shell already reads it as one literal word, and quoted otherwise.
func Word(text string) string {
	if text == "" || strings.Trim(text, plainChars) != "" {
		return Quote(text)
	}
	return text
}

// Join quotes each word of argv and joins them with spaces, so a POSIX shell reads back the same argv.
func Join(argv []string) string {
	quoted := make([]string, len(argv))
	for i, word := range argv {
		quoted[i] = Quote(word)
	}
	return strings.Join(quoted, " ")
}
