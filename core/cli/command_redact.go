package cli

import (
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/Herrscherd/herrscher/core/internal/redact"
)

const (
	headerValueGroup = 2
	nameGroup        = 2
	valueGroup       = 3
	tokenGroup       = 2
	bounds           = 2

	maxQuoteDepth = 3
	wordEnds      = " \t;&|()"
	wordQuotes    = "'\"\\$`"
	maxPasses     = 4
	maxNesting    = 3

	firstMark    = '\uE000'
	lastFreeMark = '\uF8FF'
	marksInPair  = 2

	doubleQuoted  = `"(?:(?:\\.|` + substitution + `|[^"\\])*"|(?:\\.?|[^"\\])+\z)`
	singleQuoted  = `'(?:[^']*'|[^']+\z)`
	backtick      = "`"
	curlFlags     = `-[0-9#aBfgGhIijJklLMnNOpqRsSvVZ]*`
	commandStart  = `(?i)(^|[\s'"(;&|` + backtick + `/\\])(?:`
	commandEnd    = `)(?:\.exe)?['"]?(?:\s|$)`
	ansiQuoted    = `\$'(?:\\.|[^'\\])*(?:'|\\?\z)`
	escaped       = `\\.?`
	bareChar      = `[^\s'"&;|` + backtick + `\\]`
	bareStart     = `[^\s'"&;|` + backtick + `\\-]`
	substituted   = `\\.|"(?:\\.|[^"\\])*"|'[^']*'|[^()"'\\]`
	substitution  = `\$\((?:` + substituted + `|\((?:\\.|[^()\\])*\))*\)`
	piece         = substitution + `|` + doubleQuoted + `|` + singleQuoted + `|` + escaped
	assignedValue = `(?:` + piece + `|` + bareChar + `)+`
	spacedValue   = `-?(?:` + piece + `|` + bareStart + `)(?:` + piece + `|` + bareChar + `)*`
	unsignedValue = `(?:` + piece + `|` + bareStart + `)(?:` + piece + `|` + bareChar + `)*`
	delimiter     = `(^|[\s'"(;&|` + backtick + `?=])`
	headerOption  = `(?:` + curlFlags + `H['"]?[ \t]*|--(?:proxy-)?header['"]?(?:[ \t]+|=))`
	schemeWord    = `(?i:bearer|basic|token|digest)`
)

var (
	substitutionPattern = regexp.MustCompile(substitution)
	authorizationHeader = regexp.MustCompile(`(?i)(authorization:\s*(?:bearer|basic|token)\s+)((?:` + substitution + `|""|''|\\.|[^\s'"\\])+)`)
	apiKeyHeader        = regexp.MustCompile(`(?i)(x-api-key:\s*)((?:` + substitution + `|""|''|\\.|[^\s'"\\])+)`)
	optionEquals        = regexp.MustCompile(delimiter + `(--[A-Za-z0-9][A-Za-z0-9_.-]*)['"]?=(` + assignedValue + `)`)
	optionSpaced        = regexp.MustCompile(`(^|[\s'"(;&|` + backtick + `])(--[A-Za-z0-9][A-Za-z0-9_.-]*)['"]?\s+(` + spacedValue + `)`)
	mysqlSpacedPassword = regexp.MustCompile(`(^|[\s'"(;&|` + backtick + `/])(-p)['"]?\s+(` + unsignedValue + `)`)
	mysqlAttachedPass   = regexp.MustCompile(`(^|[\s'"(;&|` + backtick + `/])(-p)(` + assignedValue + `)`)
	curlUserPassword    = regexp.MustCompile(`(^|[\s'"(;&|` + backtick + `])((?:` + curlFlags + `[uU]['"]?\s*|--(?:proxy-)?user(?:\s+|=)))(` + assignedValue + `)`)
	passwordCommands    = regexp.MustCompile(commandStart + `mysql(?:dump|admin)?|sshpass` + commandEnd)
	curlCommand         = regexp.MustCompile(commandStart + `curl` + commandEnd)
	headerCommand       = regexp.MustCompile(commandStart + `curl|wget` + commandEnd)
	headerWord          = regexp.MustCompile(`(^|[\s'"(;&|` + backtick + `])` + headerOption + `()(` + assignedValue + `)`)
	spacedHeader        = regexp.MustCompile(`(^|[\s'"(;&|` + backtick + `])` + headerOption + `([A-Za-z][A-Za-z0-9_.-]*):(?:[ \t]*` + schemeWord + `[ \t]+|[ \t]+)(` + assignedValue + `)`)
	secretHeaderStart   = regexp.MustCompile(`^([A-Za-z][A-Za-z0-9_.-]*):[ \t]*(?:` + schemeWord + `[ \t]+)?`)
	bareScheme          = regexp.MustCompile(`^` + schemeWord + `$`)
	curlCookieSpaced    = regexp.MustCompile(`(^|[\s'"(;&|` + backtick + `])(` + curlFlags + `b)['"]?[ \t]+(` + unsignedValue + `)`)
	curlCookieAttached  = regexp.MustCompile(`(^|[\s'"(;&|` + backtick + `])(` + curlFlags + `b)(` + assignedValue + `)`)
	envAssignment       = regexp.MustCompile(delimiter + `([A-Za-z_][A-Za-z0-9_]*)['"]?=(` + assignedValue + `)`)
	credentialURL       = regexp.MustCompile(`[A-Za-z][A-Za-z0-9+.-]*://[^\s'"]+`)
	urlScheme           = regexp.MustCompile(`[A-Za-z][A-Za-z0-9+.-]*://`)
	quotedString        = regexp.MustCompile(`\\[\s\S]|` + doubleQuoted + `|` + ansiQuoted + `|` + singleQuoted)
	quotedURL           = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*://[^/]*@`)
	quotedOptionName    = regexp.MustCompile(`^(?:"--[A-Za-z0-9][A-Za-z0-9_.-]*"|'--[A-Za-z0-9][A-Za-z0-9_.-]*'|"-[A-Za-z]+"|'-[A-Za-z]+')$`)
	quotedVariableName  = regexp.MustCompile(`^(?:"[A-Za-z_][A-Za-z0-9_]*"|'[A-Za-z_][A-Za-z0-9_]*')$`)
	secretOptionStart   = regexp.MustCompile(`^\s*(--[A-Za-z0-9][A-Za-z0-9_.-]*)=`)
)

type quoteMarks struct {
	open  string
	close string
}

func marksFor(line string) (quoteMarks, bool) {
	open, closing := string(firstMark), string(firstMark+1)
	if !strings.ContainsAny(line, open+closing) {
		return quoteMarks{open: open, close: closing}, true
	}
	var free []rune
	for mark := firstMark + marksInPair; mark <= lastFreeMark && len(free) < marksInPair; mark++ {
		if !strings.ContainsRune(line, mark) {
			free = append(free, mark)
		}
	}
	if len(free) < marksInPair {
		return quoteMarks{}, false
	}
	return quoteMarks{open: string(free[0]), close: string(free[1])}, true
}

// RedactCommand masks the secret values of a command line and leaves the rest
// of it byte for byte. It is a defense-in-depth heuristic: it masks only the
// forms it names, so a secret written in another form still shows.
func RedactCommand(line string) string {
	shown := line
	for range maxPasses {
		next := redactCommand(shown, 0)
		if next == shown {
			return shown
		}
		shown = next
	}
	return RedactedValue
}

func redactCommand(line string, depth int) string {
	marks, found := marksFor(line)
	if !found {
		return RedactedValue
	}
	named := make(namedMasker)
	text, quoted := hideQuoted(line, marks)
	raw := func(value string) string { return restoreQuoted(value, quoted, marks, unchangedQuote) }
	text = credentialURL.ReplaceAllStringFunc(text, redactURLUser)
	text = maskValues(text, authorizationHeader, headerValueGroup, always)
	text = maskValues(text, apiKeyHeader, headerValueGroup, always)
	text = named.mask(text, optionEquals, 0)
	text = maskValues(text, optionSpaced, valueGroup, func(groups []string) bool {
		return !isEmptyQuote(raw(groups[valueGroup])) && namedSecret(groups)
	})
	text = afterCommand(line, text, passwordCommands, func(tail string) string {
		tail = maskValues(tail, mysqlSpacedPassword, valueGroup, always)
		tail = replaceValues(tail, mysqlAttachedPass, valueGroup, func(groups []string) (string, bool) {
			return RedactedValue + afterClosingQuote(groups), attachedValue(groups)
		})
		return hideQuotedAttachedPasswords(tail, quoted, marks)
	})
	text = afterCommand(line, text, curlCommand, func(tail string) string {
		tail = replaceValues(tail, curlUserPassword, valueGroup, func(groups []string) (string, bool) {
			groups[valueGroup] = raw(groups[valueGroup])
			shown, hidden := hidePassword(groups)
			if hidden {
				shown = redactCommand(shown, depth+1)
			}
			return shown, hidden
		})
		tail = maskValues(tail, curlCookieSpaced, valueGroup, always)
		return maskValues(tail, curlCookieAttached, valueGroup, attachedValue)
	})
	text = afterCommand(line, text, headerCommand, func(tail string) string {
		tail = maskValues(tail, spacedHeader, valueGroup, namedSecret)
		return replaceValues(tail, headerWord, valueGroup, func(groups []string) (string, bool) {
			return hideHeaderValue(raw(groups[valueGroup]))
		})
	})
	text = named.mask(text, envAssignment, 0)
	text = redactKnownTokens(text)
	return restoreQuoted(text, quoted, marks, func(raw string) string {
		return redactQuoted(raw, depth)
	})
}

func afterCommand(line, text string, command *regexp.Regexp, mask func(string) string) string {
	if !command.MatchString(line) {
		return text
	}
	start := 0
	if found := command.FindStringIndex(text); found != nil {
		start = found[0]
	}
	return text[:start] + mask(text[start:])
}

func unchangedQuote(raw string) string {
	return raw
}

func hideQuoted(line string, marks quoteMarks) (string, []string) {
	var quoted []string
	var text strings.Builder
	last := 0
	for _, span := range quotedString.FindAllStringIndex(line, -1) {
		raw := line[span[0]:span[1]]
		text.WriteString(line[last:span[0]])
		last = span[1]
		if keepsQuoted(raw, line[:span[0]], line[span[1]:]) {
			text.WriteString(raw)
			continue
		}
		quoted = append(quoted, raw)
		text.WriteString(marks.open + strconv.Itoa(len(quoted)-1) + marks.close)
	}
	text.WriteString(line[last:])
	return text.String(), quoted
}

func keepsQuoted(raw, before, after string) bool {
	return strings.HasPrefix(raw, `\`) || quotedOptionName.MatchString(raw) || isEmptyQuote(raw) && startsWord(before) ||
		quotedVariableName.MatchString(raw) && strings.HasPrefix(after, "=")
}

func restoreQuoted(text string, quoted []string, marks quoteMarks, shown func(string) string) string {
	if len(quoted) == 0 {
		return text
	}
	var out strings.Builder
	rest := text
	for {
		before, after, found := strings.Cut(rest, marks.open)
		out.WriteString(before)
		if !found {
			return out.String()
		}
		digits, tail, closed := strings.Cut(after, marks.close)
		index, err := strconv.Atoi(digits)
		if !closed || err != nil || index < 0 || index >= len(quoted) {
			out.WriteString(RedactedValue)
			rest = after
			continue
		}
		out.WriteString(shown(quoted[index]))
		rest = tail
	}
}

func redactQuoted(quoted string, depth int) string {
	if ansi, found := strings.CutPrefix(quoted, "$"); found {
		return "$" + redactQuoted(ansi, depth)
	}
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
		if quotedURL.MatchString(content) {
			return quote + redactURLUser(redactKnownTokens(content)) + closing
		}
		if assigned, found := secretOptionPrefix(content); found {
			return quote + assigned + RedactedValue + closing
		}
		return quote + redactCommand(content, depth+1) + closing
	}
	unescaped, offsets := unescapeDoubleQuoted(content)
	redacted := redactUnescaped(unescaped, depth)
	if redacted == unescaped {
		return quoted
	}
	return quote + keepEscaping(content, offsets, unescaped, redacted) + closing
}

func redactUnescaped(unescaped string, depth int) string {
	if quotedURL.MatchString(unescaped) {
		return redactURLUser(redactKnownTokens(unescaped))
	}
	if assigned, found := secretOptionPrefix(unescaped); found {
		return assigned + RedactedValue
	}
	return redactCommand(unescaped, depth+1)
}

func keepEscaping(raw string, offsets []int, unescaped, redacted string) string {
	prefix := commonPrefixLength(unescaped, redacted)
	suffix := commonSuffixLength(unescaped[prefix:], redacted[prefix:])
	start := offsets[prefix]
	end := offsets[len(unescaped)-suffix]
	return raw[:start] + escapeDoubleQuoted(redacted[prefix:len(redacted)-suffix]) + raw[end:]
}

func commonPrefixLength(left, right string) int {
	length := 0
	for length < len(left) && length < len(right) && left[length] == right[length] {
		length++
	}
	return length
}

func commonSuffixLength(left, right string) int {
	length := 0
	for length < len(left) && length < len(right) && left[len(left)-1-length] == right[len(right)-1-length] {
		length++
	}
	return length
}

func secretOptionPrefix(content string) (string, bool) {
	groups := secretOptionStart.FindStringSubmatch(content)
	if len(groups) == 0 || len(groups[0]) == len(content) || !namesSecret(groups[1]) {
		return "", false
	}
	return groups[0], true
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

func unescapeDoubleQuoted(content string) (string, []int) {
	var out strings.Builder
	offsets := make([]int, 0, len(content)+1)
	for index := 0; index < len(content); index++ {
		offsets = append(offsets, index)
		if content[index] == '\\' && index+1 < len(content) && (content[index+1] == '"' || content[index+1] == '\\') {
			index++
		}
		out.WriteByte(content[index])
	}
	offsets = append(offsets, len(content))
	return out.String(), offsets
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

func attachedValue(groups []string) bool {
	opening := groups[1]
	rest, closes := strings.CutPrefix(groups[valueGroup], opening)
	if opening == "" || !strings.ContainsAny(opening, `'"`) || !closes {
		return true
	}
	return rest != "" && !unicode.IsSpace(rune(rest[0]))
}

func afterClosingQuote(groups []string) string {
	opening, value := groups[1], groups[valueGroup]
	if opening != `'` && opening != `"` || strings.HasPrefix(value, opening) {
		return ""
	}
	closing := strings.IndexByte(value, opening[0])
	if closing < 0 {
		return ""
	}
	return opening + afterWord(value[closing+1:])
}

func hideQuotedAttachedPasswords(tail string, quoted []string, marks quoteMarks) string {
	for index, raw := range quoted {
		shown, found := quotedAttachedPassword(raw)
		if !found {
			continue
		}
		token := marks.open + strconv.Itoa(index) + marks.close
		position := strings.Index(tail, token)
		if position < 0 || !startsWord(tail[:position]) {
			continue
		}
		tail = tail[:position] + shown + afterWord(tail[position+len(token):])
	}
	return tail
}

func afterWord(rest string) string {
	end := strings.IndexAny(rest, wordEnds)
	if end < 0 || strings.ContainsAny(rest[:end], wordQuotes) {
		return ""
	}
	return rest[end:]
}

func startsWord(before string) bool {
	for strings.HasSuffix(before, `""`) || strings.HasSuffix(before, "''") {
		before = before[:len(before)-2]
	}
	return before == "" || strings.ContainsRune(wordEnds, rune(before[len(before)-1]))
}

func quotedAttachedPassword(raw string) (string, bool) {
	quote := raw[:1]
	content, found := strings.CutPrefix(raw[1:], "-p")
	if quote != `'` && quote != `"` || !found || content == "" {
		return raw, false
	}
	closing := ""
	if isClosed(content, quote) {
		closing = quote
	}
	return quote + "-p" + RedactedValue + closing, true
}

func withoutPublicSuffix(segments []string) []string {
	joined := strings.Join(segments, "-")
	if strings.HasSuffix(joined, "cookie-jar") || strings.HasSuffix(joined, "idempotency-key") {
		return segments[:len(segments)-2]
	}
	return segments
}

func isEmptyQuote(value string) bool {
	return value == `""` || value == `''`
}

func namedSecret(groups []string) bool {
	return namesSecret(groups[nameGroup])
}

func namesSecret(name string) bool {
	segments := strings.FieldsFunc(strings.ToLower(name), isNameSeparator)
	if joined := strings.Join(segments, "-"); joined == "mysql-pwd" || joined == "sshpass" {
		return true
	}
	for _, segment := range withoutPublicSuffix(segments) {
		if isSecretSegment(segment) {
			return true
		}
	}
	return false
}

func secretExactSegments() []string {
	return []string{"pass", "key", "auth", "bearer", "cookie"}
}

func secretPrefixSegments() []string {
	return []string{"authoriz", "authent"}
}

func secretSuffixSegments() []string {
	return []string{
		"token",
		"secret", "secrets",
		"password", "passwords",
		"passwd", "passwds",
		"passphrase", "passphrases",
		"apikey", "apikeys",
		"credential", "credentials",
	}
}

func isSecretSegment(segment string) bool {
	return slices.Contains(secretExactSegments(), segment) ||
		slices.ContainsFunc(secretPrefixSegments(), func(prefix string) bool {
			return strings.HasPrefix(segment, prefix)
		}) ||
		slices.ContainsFunc(secretSuffixSegments(), func(suffix string) bool {
			return strings.HasSuffix(segment, suffix)
		})
}

func isNameSeparator(char rune) bool {
	return char == '-' || char == '_' || char == '.'
}

func redactKnownTokens(text string) string {
	pattern := redact.ShapePattern()
	if pattern == "" {
		return text
	}
	return maskValues(text, regexp.MustCompile(`(^|[^A-Za-z0-9_])(`+pattern+`)`), tokenGroup, always)
}

func redactURLUser(raw string) string {
	starts := urlScheme.FindAllStringIndex(raw, -1)
	if len(starts) == 0 {
		return raw
	}
	var out strings.Builder
	out.WriteString(raw[:starts[0][0]])
	for index, start := range starts {
		end := len(raw)
		if index+1 < len(starts) {
			end = starts[index+1][0]
		}
		out.WriteString(redactOneURLUser(raw[start[0]:end]))
	}
	return out.String()
}

func redactOneURLUser(raw string) string {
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

type namedCall struct {
	text    string
	pattern *regexp.Regexp
	nesting int
}

type namedMasker map[namedCall]string

func (masker namedMasker) mask(text string, pattern *regexp.Regexp, nesting int) string {
	call := namedCall{text: text, pattern: pattern, nesting: nesting}
	if shown, found := masker[call]; found {
		return shown
	}
	shown := replaceValues(text, pattern, valueGroup, func(groups []string) (string, bool) {
		if namedSecret(groups) {
			return RedactedValue, true
		}
		if nesting >= maxNesting {
			return "", false
		}
		value := groups[valueGroup]
		if !mayNameSecret(value) {
			return "", false
		}
		nested := masker.mask(masker.mask(value, optionEquals, nesting+1), envAssignment, nesting+1)
		return nested, nested != value
	})
	masker[call] = shown
	return shown
}

func mayNameSecret(text string) bool {
	lower := strings.ToLower(text)
	hints := slices.Concat([]string{"pwd"}, secretExactSegments(), secretPrefixSegments(), secretSuffixSegments())
	return slices.ContainsFunc(hints, func(hint string) bool {
		return strings.Contains(lower, hint)
	})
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
