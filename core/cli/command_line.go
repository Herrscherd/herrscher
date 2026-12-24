package cli

import (
	"strconv"
	"strings"
)

// CommandLine writes words as one line that a person can read back: a word that holds a space, a quote or an invisible character is quoted.
func CommandLine(words []string) string {
	quoted := make([]string, 0, len(words))
	for _, word := range words {
		if word == "" || strings.ContainsAny(word, " \t\"'\\") || strings.ContainsFunc(word, unprintable) {
			word = strconv.Quote(word)
		}
		quoted = append(quoted, word)
	}
	return strings.Join(quoted, " ")
}

func unprintable(char rune) bool {
	return !strconv.IsPrint(char)
}
