package cli

import (
	"slices"
	"strings"
)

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

// HasFlag reports whether args carry flag, alone or as flag=value.
func HasFlag(args []string, flag string) bool {
	return slices.ContainsFunc(args, func(arg string) bool {
		return arg == flag || strings.HasPrefix(arg, flag+"=")
	})
}

// HasPrefixWord reports whether one of args starts with prefix.
func HasPrefixWord(args []string, prefix string) bool {
	return slices.ContainsFunc(args, func(arg string) bool {
		return strings.HasPrefix(arg, prefix)
	})
}
