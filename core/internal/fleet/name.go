package fleet

import "strings"

const nameSymbols = ".-_@:"

// PlainName reports whether text can stand for a host in a command line without any quoting.
func PlainName(text string) bool {
	if text == "" || !alphaNumeric(rune(text[0])) {
		return false
	}
	for _, char := range text {
		if !alphaNumeric(char) && !strings.ContainsRune(nameSymbols, char) {
			return false
		}
	}
	return true
}

func alphaNumeric(char rune) bool {
	return char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z' || char >= '0' && char <= '9'
}
