package manager

import (
	"regexp"
	"strings"
)

const maxGateways = 16

var gatewayKindRe = regexp.MustCompile(`^[a-z0-9_-]+$`)

// ParseGateways turns the gateways flag into the ordered gateway set of a session.
func ParseGateways(list string, terminalOnly bool, defaults []string) []string {
	if strings.TrimSpace(list) == "" {
		return gatewayDefault(terminalOnly, defaults)
	}
	out := make([]string, 0, maxGateways)
	seen := make(map[string]bool)
	for _, part := range strings.Split(list, ",") {
		part = strings.ToLower(strings.TrimSpace(part))
		if part == "" || seen[part] || !gatewayKindRe.MatchString(part) {
			continue
		}
		seen[part] = true
		out = append(out, part)
		if len(out) == maxGateways {
			break
		}
	}
	if len(out) > 0 {
		return out
	}
	return gatewayDefault(terminalOnly, defaults)
}

func gatewayDefault(terminalOnly bool, defaults []string) []string {
	if terminalOnly {
		return []string{terminalPlace}
	}
	return append([]string(nil), defaults...)
}
