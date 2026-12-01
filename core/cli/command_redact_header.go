package cli

import "strings"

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
		return maskWholeWhenColon(value)
	}
	user, password := value[:colon], value[colon+1:]
	return user + ":" + RedactedValue + closingParens(password) + quoteLeftOpen(user), true
}

func maskWholeWhenColon(value string) (string, bool) {
	if !strings.Contains(value, ":") {
		return value, false
	}
	return RedactedValue, true
}

func colonOutsideSubstitution(value string) int {
	start := 0
	for _, span := range substitutionPattern.FindAllStringIndex(value, -1) {
		if colon := strings.IndexByte(value[start:span[0]], ':'); colon >= 0 {
			return start + colon
		}
		start = span[1]
	}
	if colon := strings.IndexByte(value[start:], ':'); colon >= 0 {
		return start + colon
	}
	return -1
}

func closingParens(password string) string {
	outside := substitutionPattern.ReplaceAllString(password, "")
	return strings.Repeat(")", max(0, min(trailingParens(outside), unopenedParens(outside))))
}

func trailingParens(text string) int {
	return strings.Count(text[len(strings.TrimRight(text, `)"'`)):], ")")
}

func unopenedParens(text string) int {
	return strings.Count(text, ")") - strings.Count(text, "(")
}

func quoteLeftOpen(text string) string {
	open := byte(0)
	for index := 0; index < len(text); index++ {
		char := text[index]
		switch {
		case char == '\\' && open != '\'':
			index++
		case open == 0 && char == '$' && index+1 < len(text) && text[index+1] == '\'':
			open = ansiQuote
			index++
		case open == 0 && (char == '\'' || char == '"'):
			open = char
		case char == closingQuote(open):
			open = 0
		}
	}
	if open == 0 {
		return ""
	}
	return string(closingQuote(open))
}

const ansiQuote = '$'

func closingQuote(open byte) byte {
	if open == ansiQuote {
		return '\''
	}
	return open
}
