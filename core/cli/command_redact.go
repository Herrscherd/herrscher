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

	doubleQuoted  = `"(?:(?:\\.|[^"\\])*"|(?:\\.?|[^"\\])+\z)`
	singleQuoted  = `'(?:[^']*'|[^']+\z)`
	escaped       = `\\.?`
	bareChar      = `[^\s'"&;|\\]`
	bareStart     = `[^\s'"&;|\\-]`
	piece         = doubleQuoted + `|` + singleQuoted + `|` + escaped
	assignedValue = `(?:` + piece + `|` + bareChar + `)+`
	spacedValue   = `-?(?:` + piece + `|` + bareStart + `)(?:` + piece + `|` + bareChar + `)*`
	unsignedValue = `(?:` + piece + `|` + bareStart + `)(?:` + piece + `|` + bareChar + `)*`
	delimiter     = `(^|[\s'"(;&|?=])`
)

var (
	authorizationHeader = regexp.MustCompile(`(?i)(authorization:\s*(?:bearer|basic|token)\s+)([^\s'"]+)`)
	apiKeyHeader        = regexp.MustCompile(`(?i)(x-api-key:\s*)([^\s'"]+)`)
	optionEquals        = regexp.MustCompile(delimiter + `(--[A-Za-z0-9][A-Za-z0-9_.-]*)=(` + assignedValue + `)`)
	optionSpaced        = regexp.MustCompile(`(^|[\s'"(;&|])(--[A-Za-z0-9][A-Za-z0-9_.-]*)\s+(` + spacedValue + `)`)
	mysqlSpacedPassword = regexp.MustCompile(`(^|[\s'"(;&|/])(-p)\s+(` + unsignedValue + `)`)
	mysqlAttachedPass   = regexp.MustCompile(`(^|[\s'"(;&|/])(-p)(` + assignedValue + `)`)
	curlUserPassword    = regexp.MustCompile(`(^|[\s'"(;&|])((?:-u\s*|--user(?:\s+|=)))(` + assignedValue + `)`)
	mysqlCommand        = regexp.MustCompile(`(^|[\s'"(;&|/])mysql(?:dump|admin)?(?:\s|$)`)
	curlCommand         = regexp.MustCompile(`(^|[\s'"(;&|/])curl(?:\s|$)`)
	envAssignment       = regexp.MustCompile(delimiter + `([A-Za-z_][A-Za-z0-9_]*)=(` + assignedValue + `)`)
	credentialURL       = regexp.MustCompile(`[A-Za-z][A-Za-z0-9+.-]*://[^\s'"]+`)
	quotedString        = regexp.MustCompile(doubleQuoted + `|` + singleQuoted)
	knownToken          = regexp.MustCompile(`(^|[^A-Za-z0-9_])((?:ghp_|gho_|github_pat_|glpat-|xoxb-|xoxp-|sk-|AKIA)[A-Za-z0-9_-]{16,})`)
)

// RedactCommand masks the secret values of a command line and leaves the rest
// of it byte for byte. It is a defense-in-depth heuristic: it masks only the
// forms it names, so a secret written in another form still shows.
func RedactCommand(line string) string {
	text := quotedString.ReplaceAllStringFunc(line, redactQuotedContent)
	text = credentialURL.ReplaceAllStringFunc(text, redactURLUser)
	text = maskValues(text, authorizationHeader, headerGroup, always)
	text = maskValues(text, apiKeyHeader, headerGroup, always)
	text = maskValues(text, optionEquals, valueGroup, namedSecret)
	text = maskValues(text, optionSpaced, valueGroup, namedSecret)
	if mysqlCommand.MatchString(line) {
		text = maskValues(text, mysqlSpacedPassword, valueGroup, always)
		text = maskValues(text, mysqlAttachedPass, valueGroup, always)
	}
	if curlCommand.MatchString(line) {
		text = replaceValues(text, curlUserPassword, valueGroup, hidePassword)
	}
	text = maskValues(text, envAssignment, valueGroup, namedSecret)
	return maskValues(text, knownToken, tokenGroup, always)
}

func redactQuotedContent(quoted string) string {
	quote := quoted[:1]
	content := quoted[1:]
	closing := ""
	if len(content) > 0 && strings.HasSuffix(content, quote) {
		closing = quote
		content = content[:len(content)-1]
	}
	return quote + RedactCommand(content) + closing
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
	if strings.HasPrefix(segment, "authoriz") || strings.HasPrefix(segment, "authent") {
		return true
	}
	return slices.ContainsFunc([]string{
		"token",
		"secret", "secrets",
		"password", "passwords",
		"passwd", "passwds",
		"apikey", "apikeys",
		"credential", "credentials",
	}, func(suffix string) bool {
		return strings.HasSuffix(segment, suffix)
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
