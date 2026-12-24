package cli

import "strings"

// AlwaysHuman is the decision rule of a leaf whose every call waits for a person.
func AlwaysHuman([]string) bool { return true }

// FirstOperand returns the value given by flag, else the first positional operand of rest, trimmed; it is empty when neither is given.
func FirstOperand(flag string, rest []string) string {
	if value := strings.TrimSpace(flag); value != "" {
		return value
	}
	if len(rest) > 0 {
		return strings.TrimSpace(rest[0])
	}
	return ""
}
