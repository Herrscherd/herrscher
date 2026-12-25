package sessionforge

import (
	"strings"
)

// SameAccount reports whether two forge logins name the same account, ignoring case; an empty login names none.
func SameAccount(left, right string) bool {
	return left != "" && right != "" && strings.EqualFold(left, right)
}
