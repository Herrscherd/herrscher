package cli

import (
	"net/url"
	"regexp"
	"slices"
	"strings"
)

const (
	headerGroup = 2
	nameGroup   = 2
	valueGroup  = 3
	tokenGroup  = 2
	bounds      = 2

	doubleQuoted    = `"(?:\\.?|[^"\\])*"?`
	singleQuoted    = `'[^']*'?`
	bareValue       = `[^\s'"&;|]+`
	dashedBareValue = `-?[^\s'"&;|-][^\s'"&;|]*`
	assignedValue   = doubleQuoted + `|` + singleQuoted + `|` + bareValue
	spacedValue     = doubleQuoted + `|` + singleQuoted + `|` + dashedBareValue
	delimiter       = `(^|[\s'"(;&|?])`
)

var (
	authorizationHeader = regexp.MustCompile(`(?i)(authorization:\s*(?:bearer|basic)\s+)([^\s'"]+)`)
	apiKeyHeader        = regexp.MustCompile(`(?i)(x-api-key:\s*)([^\s'"]+)`)
	optionEquals        = regexp.MustCompile(delimiter + `(--[A-Za-z0-9][A-Za-z0-9_.-]*)=(` + assignedValue + `)`)
	optionSpaced        = regexp.MustCompile(`(^|[\s'"(;&|])(--[A-Za-z0-9][A-Za-z0-9_.-]*)\s+(` + spacedValue + `)`)
	mysqlShortPassword  = regexp.MustCompile(`(^|[\s'"(;&|])(-p)\s*(` + spacedValue + `)`)
	curlUserPassword    = regexp.MustCompile(`(^|[\s'"(;&|])((?:-u|--user)(?:\s+|=))(` + assignedValue + `)`)
	mysqlCommand        = regexp.MustCompile(`(^|[\s'"(;&|/])mysql(?:dump|admin)?(?:\s|$)`)
	curlCommand         = regexp.MustCompile(`(^|[\s'"(;&|/])curl(?:\s|$)`)
	envAssignment       = regexp.MustCompile(delimiter + `([A-Za-z_][A-Za-z0-9_]*)=(` + assignedValue + `)`)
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
	if curlCommand.MatchString(line) {
		text = replaceValues(text, curlUserPassword, valueGroup, hidePassword)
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
		if isSecretSegment(segment) {
			return true
		}
	}
	return false
}

func isSecretSegment(segment string) bool {
	switch segment {
	case "pass", "key", "auth":
		return true
	}
	return slices.ContainsFunc([]string{"token", "secret", "password", "passwd", "apikey", "credential"}, func(word string) bool {
		return strings.HasSuffix(segment, word)
	})
}

func isNameSeparator(char rune) bool {
	return char == '-' || char == '_'
}

func hidePassword(groups []string) (string, bool) {
	value := groups[valueGroup]
	quote := ""
	if strings.HasPrefix(value, "'") || strings.HasPrefix(value, `"`) {
		quote = value[:1]
	}
	body := value[len(quote):]
	closing := ""
	if quote != "" && strings.HasSuffix(body, quote) {
		closing = quote
		body = body[:len(body)-1]
	}
	user, _, found := strings.Cut(body, ":")
	if !found {
		return value, false
	}
	return quote + user + ":" + RedactedValue + closing, true
}

func redactURLUser(raw string) string {
	parsed, err := url.Parse(raw)
	if err == nil && parsed.User != nil {
		return redactCredentials(raw)
	}
	if hasUserinfo(raw) {
		return RedactedValue
	}
	return raw
}

func hasUserinfo(raw string) bool {
	_, afterScheme, found := strings.Cut(raw, "://")
	authority, _, _ := strings.Cut(afterScheme, "/")
	return found && strings.Contains(authority, "@")
}

func maskValues(text string, pattern *regexp.Regexp, value int, secret func([]string) bool) string {
	return replaceValues(text, pattern, value, func(groups []string) (string, bool) {
		return RedactedValue, secret(groups)
	})
}

func replaceValues(text string, pattern *regexp.Regexp, value int, replace func([]string) (string, bool)) string {
	var out strings.Builder
	last := 0
	for _, index := range pattern.FindAllStringSubmatchIndex(text, -1) {
		shown, ok := replace(submatches(text, index))
		if !ok {
			continue
		}
		out.WriteString(text[last:index[bounds*value]])
		out.WriteString(shown)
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
