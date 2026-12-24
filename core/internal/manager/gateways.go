package manager

import (
	"regexp"
	"strings"

	"github.com/Herrscherd/herrscher/core/cli"
)

const maxGateways = 16

var gatewayKindRe = regexp.MustCompile(`^[a-z0-9_-]+$`)

// ParseGateways turns the gateways flag into the ordered gateway set of a session. A home with no chat gateway has none, so a list given for it is refused.
func ParseGateways(list string, hasChatGateway bool, defaults []string) ([]string, error) {
	if !hasChatGateway {
		if strings.TrimSpace(list) == "" {
			return nil, nil
		}
		return nil, &cli.InvalidValueError{Field: "gateways", Value: list, Hint: "this home has no chat gateway, so a session in it takes none"}
	}
	if strings.TrimSpace(list) == "" {
		return append([]string(nil), defaults...), nil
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
		return out, nil
	}
	return append([]string(nil), defaults...), nil
}
