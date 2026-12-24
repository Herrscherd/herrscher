package projects

import (
	"slices"
	"strings"
)

func parseClosed[Word ~string](text string, values []Word) (Word, bool) {
	word := Word(strings.ToLower(strings.TrimSpace(text)))
	if slices.Contains(values, word) {
		return word, true
	}
	var zero Word
	return zero, false
}
