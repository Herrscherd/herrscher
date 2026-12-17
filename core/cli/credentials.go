package cli

import (
	"net/url"
	"strings"
)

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
	parsed.RawQuery = redactQuery(parsed.RawQuery)
	parsed.Fragment = ""
	parsed.RawFragment = ""
	return parsed.String()
}

func redactQuery(raw string) string {
	pairs := strings.Split(raw, "&")
	redacted := make([]string, 0, len(pairs))
	for _, pair := range pairs {
		redacted = append(redacted, redactQueryPair(pair))
	}
	return strings.Join(redacted, "&")
}

func redactQueryPair(pair string) string {
	if pair == "" {
		return pair
	}
	name, _, hasValue := strings.Cut(pair, "=")
	if !hasValue {
		return RedactedValue
	}
	return name + "=" + RedactedValue
}
