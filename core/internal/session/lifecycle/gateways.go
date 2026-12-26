package lifecycle

import (
	"regexp"
	"slices"
	"strings"

	"github.com/Herrscherd/herrscher/core/cli"
)

const maxGateways = 16

var gatewayName = regexp.MustCompile(`^[a-z0-9_-]+$`)

func (d *Desk) gatewaysOf(list string, chatServesHome bool) ([]string, error) {
	named := strings.TrimSpace(list) != ""
	switch {
	case !chatServesHome && named:
		return nil, &cli.InvalidValueError{Field: "gateways", Value: list, Hint: "this home has no chat gateway, so a session in it takes none"}
	case !chatServesHome:
		return nil, nil
	}
	if chosen := gatewaysIn(list); len(chosen) > 0 {
		return chosen, nil
	}
	return slices.Clone(d.DefaultGateways), nil
}

func gatewaysIn(list string) []string {
	var chosen []string
	for part := range strings.SplitSeq(list, ",") {
		name := strings.ToLower(strings.TrimSpace(part))
		if len(chosen) < maxGateways && gatewayName.MatchString(name) && !slices.Contains(chosen, name) {
			chosen = append(chosen, name)
		}
	}
	return chosen
}
