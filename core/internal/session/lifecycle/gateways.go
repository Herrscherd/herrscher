package lifecycle

import (
	"regexp"
	"slices"
	"strings"
)

const maxGateways = 16

var gatewayName = regexp.MustCompile(`^[a-z0-9_-]+$`)

func (d *Desk) gatewaysOf(list string, chatServesHome bool) ([]string, error) {
	named := strings.TrimSpace(list) != ""
	switch {
	case !chatServesHome && named:
		return nil, &NoChatError{Gateways: list}
	case !chatServesHome:
		return nil, nil
	}
	if chosen := gatewaysIn(list); len(chosen) > 0 {
		return chosen, nil
	}
	return d.defaultGateways(), nil
}

func (d *Desk) defaultGateways() []string {
	if d.DefaultGateways == nil {
		return nil
	}
	return slices.Clone(d.DefaultGateways())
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
