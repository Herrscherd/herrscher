package cli

import (
	"net/url"
	"strings"
)

func redactCredentials(value string) string {
	_, rest, isURL := strings.Cut(value, "://")
	if !isURL {
		return value
	}
	parsed, err := url.Parse(value)
	if err != nil {
		if strings.Contains(rest, "@") {
			return RedactedValue
		}
		return value
	}
	if parsed.User == nil {
		return value
	}
	parsed.User = nil
	return parsed.String()
}
