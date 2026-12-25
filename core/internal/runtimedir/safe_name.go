package runtimedir

import "strings"

// SafeName folds a session name or an instance id down to what is safe in a file name: any rune outside
// [a-zA-Z0-9-_] becomes "-".
func SafeName(name string) string {
	return strings.Map(func(char rune) rune {
		switch {
		case char >= 'a' && char <= 'z', char >= 'A' && char <= 'Z', char >= '0' && char <= '9', char == '-', char == '_':
			return char
		default:
			return '-'
		}
	}, name)
}
