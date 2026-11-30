package cli

import (
	"net/url"
	"strings"
)

const redactedQuery = "…"

func isURL(value string) bool {
	return strings.Contains(value, "://")
}

func redactCredentials(value string) string {
	if !isURL(value) {
		return value
	}
	_, afterScheme, _ := strings.Cut(value, "://")
	parsed, err := url.Parse(value)
	if err != nil {
		if strings.ContainsAny(afterScheme, "@?#") {
			return RedactedValue
		}
		return value
	}
	if parsed.User == nil && parsed.RawQuery == "" && parsed.Fragment == "" && parsed.RawFragment == "" {
		return value
	}
	parsed.User = nil
	if parsed.RawQuery != "" {
		parsed.RawQuery = redactedQuery
	}
	parsed.Fragment = ""
	parsed.RawFragment = ""
	return parsed.String()
}
