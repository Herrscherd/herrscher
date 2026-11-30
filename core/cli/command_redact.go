package cli

import (
	"net/url"
	"regexp"
	"strings"
)

const (
	headerGroup = 2
	nameGroup   = 2
	valueGroup  = 3
	tokenGroup  = 2
	bounds      = 2
)

var (
	authorizationHeader = regexp.MustCompile(`(?i)(authorization:\s*(?:bearer|basic)\s+)([^\s'"]+)`)
	apiKeyHeader        = regexp.MustCompile(`(?i)(x-api-key:\s*)([^\s'"]+)`)
	optionEquals        = regexp.MustCompile(`(^|[\s'"(;&|])(--[A-Za-z0-9][A-Za-z0-9_.-]*)=('[^']*'|"[^"]*"|[^\s'"]+)`)
	optionSpaced        = regexp.MustCompile(`(^|[\s'"(;&|])(--[A-Za-z0-9][A-Za-z0-9_.-]*)\s+('[^']*'|"[^"]*"|[^\s'"-][^\s'"]*)`)
	mysqlShortPassword  = regexp.MustCompile(`(^|[\s'"(;&|])(-p)\s+('[^']*'|"[^"]*"|[^\s'"-][^\s'"]*)`)
	mysqlCommand        = regexp.MustCompile(`\bmysql(?:dump|admin)?\b`)
	envAssignment       = regexp.MustCompile(`(^|[\s'"(;&|])([A-Za-z_][A-Za-z0-9_]*)=('[^']*'|"[^"]*"|[^\s'"]+)`)
	credentialURL       = regexp.MustCompile(`[A-Za-z][A-Za-z0-9+.-]*://[^\s'"]+`)
	knownToken          = regexp.MustCompile(`(^|[^A-Za-z0-9_-])((?:ghp_|gho_|github_pat_|glpat-|xoxb-|xoxp-|sk-|AKIA)[A-Za-z0-9_-]{16,})`)
)

// RedactCommand masks the secret values of a command line and leaves the rest
// of it byte for byte. It is a defense-in-depth heuristic: it masks only the
// forms it names, so a secret written in another form still shows.
func RedactCommand(line string) string {
	text := credentialURL.ReplaceAllStringFunc(line, redactURLUser)
	text = maskValues(text, authorizationHeader, headerGroup, always)
	text = maskValues(text, apiKeyHeader, headerGroup, always)
	text = maskValues(text, optionEquals, valueGroup, namedSecret)
	text = maskValues(text, optionSpaced, valueGroup, namedSecret)
	if mysqlCommand.MatchString(line) {
		text = maskValues(text, mysqlShortPassword, valueGroup, always)
	}
	text = maskValues(text, envAssignment, valueGroup, namedSecret)
	return maskValues(text, knownToken, tokenGroup, always)
}

func always([]string) bool {
	return true
}

func namedSecret(groups []string) bool {
	return namesSecret(groups[nameGroup])
}

func namesSecret(name string) bool {
	for _, segment := range strings.FieldsFunc(strings.ToLower(name), isNameSeparator) {
		if isSecretWord(segment) {
			return true
		}
	}
	return false
}

func isSecretWord(segment string) bool {
	switch segment {
	case "token", "secret", "password", "passwd", "pass", "key", "auth", "credential", "apikey":
		return true
	}
	return false
}

func isNameSeparator(char rune) bool {
	return char == '-' || char == '_'
}

func redactURLUser(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.User == nil {
		return raw
	}
	return redactCredentials(raw)
}

func maskValues(text string, pattern *regexp.Regexp, value int, secret func([]string) bool) string {
	var out strings.Builder
	last := 0
	for _, index := range pattern.FindAllStringSubmatchIndex(text, -1) {
		if !secret(submatches(text, index)) {
			continue
		}
		out.WriteString(text[last:index[bounds*value]])
		out.WriteString(RedactedValue)
		last = index[bounds*value+1]
	}
	out.WriteString(text[last:])
	return out.String()
}

func submatches(text string, index []int) []string {
	groups := make([]string, len(index)/bounds)
	for group := range groups {
		if index[bounds*group] >= 0 {
			groups[group] = text[index[bounds*group]:index[bounds*group+1]]
		}
	}
	return groups
}
