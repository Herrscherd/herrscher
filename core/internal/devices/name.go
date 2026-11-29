package devices

import (
	"unicode"
	"unicode/utf8"
)

const maxNameRunes = 64

func validName(name string) bool {
	if !utf8.ValidString(name) || utf8.RuneCountInString(name) > maxNameRunes {
		return false
	}
	for _, char := range name {
		if !unicode.IsPrint(char) {
			return false
		}
	}
	return true
}
