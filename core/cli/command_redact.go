package cli

import (
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const (
	headerGroup = 2
	nameGroup   = 2
	valueGroup  = 3
	tokenGroup  = 2
	bounds      = 2

	maxQuoteDepth = 3

	placeholderOpen  = "\uE000"
	placeholderClose = "\uE001"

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
	placeholder         = regexp.MustCompile(placeholderOpen + `\d+` + placeholderClose)
	knownToken          = regexp.MustCompile(`(^|[^A-Za-z0-9_])((?:ghp_|gho_|github_pat_|glpat-|xoxb-|xoxp-|sk-|AKIA)[A-Za-z0-9_-]{16,})`)
)

// RedactCommand masks the secret values of a command line and leaves the rest
// of it byte for byte. It is a defense-in-depth heuristic: it masks only the
// forms it names, so a secret written in another form still shows.
func RedactCommand(line string) string {
	return redactCommand(line, 0)
}

func redactCommand(line string, depth int) string {
	text, quoted := hideQuoted(line)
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
		text = replaceValues(text, curlUserPassword, valueGroup, func(groups []string) (string, bool) {
			groups[valueGroup] = restoreQuoted(groups[valueGroup], quoted, func(raw string) string { return raw })
			return hidePassword(groups)
		})
	}
	text = maskValues(text, envAssignment, valueGroup, namedSecret)
	text = maskValues(text, knownToken, tokenGroup, always)
	return restoreQuoted(text, quoted, func(raw string) string {
		return redactQuoted(raw, depth)
	})
}

func hideQuoted(line string) (string, []string) {
	if strings.ContainsAny(line, placeholderOpen+placeholderClose) {
		return line, nil
	}
	var quoted []string
	text := quotedString.ReplaceAllStringFunc(line, func(raw string) string {
		quoted = append(quoted, raw)
		return placeholderOpen + strconv.Itoa(len(quoted)-1) + placeholderClose
	})
	return text, quoted
}

func restoreQuoted(text string, quoted []string, shown func(string) string) string {
	if len(quoted) == 0 {
		return text
	}
	return placeholder.ReplaceAllStringFunc(text, func(mark string) string {
		index, err := strconv.Atoi(strings.Trim(mark, placeholderOpen+placeholderClose))
		if err != nil || index >= len(quoted) {
			return RedactedValue
		}
		return shown(quoted[index])
	})
}

func redactQuoted(quoted string, depth int) string {
	quote := quoted[:1]
	content := quoted[1:]
	closing := ""
	if isClosed(content, quote) {
		closing = quote
		content = content[:len(content)-1]
	}
	if depth >= maxQuoteDepth {
		return quote + RedactedValue + closing
	}
	if quote == "'" {
		return quote + redactCommand(content, depth+1) + closing
	}
	unescaped := unescapeDoubleQuoted(content)
	redacted := redactCommand(unescaped, depth+1)
	if redacted == unescaped {
		return quoted
	}
	return quote + escapeDoubleQuoted(redacted) + closing
}

func isClosed(content, quote string) bool {
	if !strings.HasSuffix(content, quote) {
		return false
	}
	if quote == "'" {
		return true
	}
	body := content[:len(content)-1]
	backslashes := len(body) - len(strings.TrimRight(body, `\`))
	return backslashes%2 == 0
}

func unescapeDoubleQuoted(content string) string {
	var out strings.Builder
	for index := 0; index < len(content); index++ {
		if content[index] == '\\' && index+1 < len(content) && (content[index+1] == '"' || content[index+1] == '\\') {
			index++
		}
		out.WriteByte(content[index])
	}
	return out.String()
}

func escapeDoubleQuoted(text string) string {
	var out strings.Builder
	for index := range len(text) {
		char := text[index]
		switch {
		case char == '"':
			out.WriteString(`\"`)
		case char == '\\' && (index+1 == len(text) || text[index+1] == '"' || text[index+1] == '\\'):
			out.WriteString(`\\`)
		default:
			out.WriteByte(char)
		}
	}
	return out.String()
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
