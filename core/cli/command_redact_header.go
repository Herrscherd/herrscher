package cli

import (
	"slices"
	"strings"
)

func hideHeaderValue(word string) (string, bool) {
	unquoted, offsets := unquoteWord(word)
	start := secretHeaderStart.FindStringSubmatch(unquoted)
	if len(start) == 0 || !namesSecret(start[1]) || !hasHeaderValue(unquoted[len(start[0]):]) {
		return word, false
	}
	kept := word[:offsets[len(start[0])]]
	return kept + RedactedValue + quoteLeftOpen(kept), true
}

func hasHeaderValue(rest string) bool {
	return rest != "" && !bareScheme.MatchString(rest)
}

func unquoteWord(word string) (string, []int) {
	var unquoted strings.Builder
	var offsets []int
	open := byte(0)
	for index := 0; index < len(word); index++ {
		char := word[index]
		switch {
		case open == 0 && char == '$' && index+1 < len(word) && word[index+1] == '\'':
			continue
		case char == '\\' && open != '\'' && index+1 < len(word):
			offsets = append(offsets, index)
			index++
			unquoted.WriteByte(word[index])
		case open == 0 && (char == '\'' || char == '"'):
			open = char
		case char == open:
			open = 0
		default:
			offsets = append(offsets, index)
			unquoted.WriteByte(char)
		}
	}
	return unquoted.String(), append(offsets, len(word))
}

func hidePassword(groups []string) (string, bool) {
	value := groups[valueGroup]
	colon := colonOutsideSubstitution(value)
	if colon < 0 || strings.Contains(value[:colon], ":") {
		return wholeWhenSubstituted(value)
	}
	user, password := value[:colon], value[colon+1:]
	return user + ":" + RedactedValue + closingParens(password) + quoteLeftOpen(user), true
}

func wholeWhenSubstituted(value string) (string, bool) {
	if !strings.Contains(value, ":") {
		return value, false
	}
	return RedactedValue, true
}

func colonOutsideSubstitution(value string) int {
	spans := substitutionPattern.FindAllStringIndex(value, -1)
	for index := range len(value) {
		within := func(span []int) bool { return span[0] <= index && index < span[1] }
		if value[index] == ':' && !slices.ContainsFunc(spans, within) {
			return index
		}
	}
	return -1
}

func closingParens(password string) string {
	outside := substitutionPattern.ReplaceAllString(password, "")
	trailing := strings.Count(outside[len(strings.TrimRight(outside, `)"'`)):], ")")
	unopened := strings.Count(outside, ")") - strings.Count(outside, "(")
	return strings.Repeat(")", max(0, min(trailing, unopened)))
}

func quoteLeftOpen(text string) string {
	open := byte(0)
	for index := 0; index < len(text); index++ {
		char := text[index]
		switch {
		case char == '\\' && open != '\'':
			index++
		case open == 0 && (char == '\'' || char == '"'):
			open = char
		case char == open:
			open = 0
		}
	}
	if open == 0 {
		return ""
	}
	return string(open)
}
