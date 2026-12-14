package clitext

import "strings"

// JoinWords renders the values of a closed set in order, separated by sep.
func JoinWords[T ~string](words []T, sep string) string {
	names := make([]string, 0, len(words))
	for _, word := range words {
		names = append(names, string(word))
	}
	return strings.Join(names, sep)
}
