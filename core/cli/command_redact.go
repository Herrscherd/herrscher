package cli

import (
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

const (
	headerGroup = 2
	nameGroup   = 2
	valueGroup  = 3
	tokenGroup  = 2
	bounds      = 2

	maxQuoteDepth = 3
	maxPasses     = 4
	maxNesting    = 3

	firstMark    = '\uE000'
	lastFreeMark = '\uF8FF'
	marksInPair  = 2

	doubleQuoted  = `"(?:(?:\\.|[^"\\])*"|(?:\\.?|[^"\\])+\z)`
	singleQuoted  = `'(?:[^']*'|[^']+\z)`
	ansiQuoted    = `\$'(?:\\.|[^'\\])*(?:'|\\?\z)`
	escaped       = `\\.?`
	bareChar      = `[^\s'"&;|\\]`
	bareStart     = `[^\s'"&;|\\-]`
	piece         = doubleQuoted + `|` + singleQuoted + `|` + escaped
	assignedValue = `(?:` + piece + `|` + bareChar + `)+`
	spacedValue   = `-?(?:` + piece + `|` + bareStart + `)(?:` + piece + `|` + bareChar + `)*`
	unsignedValue = `(?:` + piece + `|` + bareStart + `)(?:` + piece + `|` + bareChar + `)*`
	delimiter     = `(^|[\s'"(;&|?=])`
	headerOption  = `(?:-[A-Za-z]*H['"]?[ \t]*|--header['"]?(?:[ \t]+|=))`
	schemeWord    = `(?i:bearer|basic|token|digest)`
)

var (
	authorizationHeader = regexp.MustCompile(`(?i)(authorization:\s*(?:bearer|basic|token)\s+)([^\s'"]+)`)
	apiKeyHeader        = regexp.MustCompile(`(?i)(x-api-key:\s*)([^\s'"]+)`)
	optionEquals        = regexp.MustCompile(delimiter + `(--[A-Za-z0-9][A-Za-z0-9_.-]*)['"]?=(` + assignedValue + `)`)
	optionSpaced        = regexp.MustCompile(`(^|[\s'"(;&|])(--[A-Za-z0-9][A-Za-z0-9_.-]*)['"]?\s+(` + spacedValue + `)`)
	mysqlSpacedPassword = regexp.MustCompile(`(^|[\s'"(;&|/])(-p)['"]?\s+(` + unsignedValue + `)`)
	mysqlAttachedPass   = regexp.MustCompile(`(^|[\s'"(;&|/])(-p)(` + assignedValue + `)`)
	curlUserPassword    = regexp.MustCompile(`(^|[\s'"(;&|])((?:-[A-Za-z]*[uU]['"]?\s*|--(?:proxy-)?user(?:\s+|=)))(` + assignedValue + `)`)
	mysqlCommand        = regexp.MustCompile(`(^|[\s'"(;&|/])mysql(?:dump|admin)?(?:\s|$)`)
	curlCommand         = regexp.MustCompile(`(^|[\s'"(;&|/])curl(?:\s|$)`)
	headerCommand       = regexp.MustCompile(`(^|[\s'"(;&|/])(?:curl|wget)(?:\s|$)`)
	sshpassCommand      = regexp.MustCompile(`(^|[\s'"(;&|/])sshpass(?:\s|$)`)
	headerWord          = regexp.MustCompile(`(^|[\s'"(;&|])` + headerOption + `()(` + assignedValue + `)`)
	spacedHeader        = regexp.MustCompile(`(^|[\s'"(;&|])` + headerOption + `([A-Za-z][A-Za-z0-9_.-]*):(?:[ \t]*` + schemeWord + `[ \t]+|[ \t]+)(` + assignedValue + `)`)
	secretHeaderStart   = regexp.MustCompile(`^([A-Za-z][A-Za-z0-9_.-]*):[ \t]*(?:` + schemeWord + `[ \t]+)?`)
	bareScheme          = regexp.MustCompile(`^` + schemeWord + `$`)
	curlCookieSpaced    = regexp.MustCompile(`(^|[\s'"(;&|])(-[A-Za-z]*b)['"]?[ \t]+(` + unsignedValue + `)`)
	curlCookieAttached  = regexp.MustCompile(`(^|[\s'"(;&|])(-[A-Za-z]*b)(` + assignedValue + `)`)
	envAssignment       = regexp.MustCompile(delimiter + `([A-Za-z_][A-Za-z0-9_]*)=(` + assignedValue + `)`)
	credentialURL       = regexp.MustCompile(`[A-Za-z][A-Za-z0-9+.-]*://[^\s'"]+`)
	urlScheme           = regexp.MustCompile(`[A-Za-z][A-Za-z0-9+.-]*://`)
	quotedString        = regexp.MustCompile(doubleQuoted + `|` + ansiQuoted + `|` + singleQuoted)
	quotedURL           = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*://[^/]*@`)
	quotedOptionName    = regexp.MustCompile(`^(?:"--[A-Za-z0-9][A-Za-z0-9_.-]*"|'--[A-Za-z0-9][A-Za-z0-9_.-]*'|"-[A-Za-z]+"|'-[A-Za-z]+')$`)
	secretOptionStart   = regexp.MustCompile(`^\s*(--[A-Za-z0-9][A-Za-z0-9_.-]*)=`)
	knownToken          = regexp.MustCompile(`(^|[^A-Za-z0-9_])((?:ghp_|gho_|github_pat_|glpat-|xoxb-|xoxp-|sk-|AKIA)[A-Za-z0-9_-]{16,})`)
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
	text, quoted := hideQuoted(line, marks)
	text = credentialURL.ReplaceAllStringFunc(text, redactURLUser)
	text = maskValues(text, authorizationHeader, headerGroup, always)
	text = maskValues(text, apiKeyHeader, headerGroup, always)
	text = maskNamedValues(text, optionEquals, 0)
	text = maskValues(text, optionSpaced, valueGroup, namedSecret)
	if mysqlCommand.MatchString(line) || sshpassCommand.MatchString(line) {
		text = maskValues(text, mysqlSpacedPassword, valueGroup, always)
		text = maskValues(text, mysqlAttachedPass, valueGroup, attachedValue)
	}
	if curlCommand.MatchString(line) {
		text = replaceValues(text, curlUserPassword, valueGroup, func(groups []string) (string, bool) {
			groups[valueGroup] = restoreQuoted(groups[valueGroup], quoted, marks, func(raw string) string { return raw })
			return hidePassword(groups)
		})
		text = maskValues(text, curlCookieSpaced, valueGroup, always)
		text = maskValues(text, curlCookieAttached, valueGroup, attachedValue)
	}
	if headerCommand.MatchString(line) {
		text = maskValues(text, spacedHeader, valueGroup, namedSecret)
		text = replaceValues(text, headerWord, valueGroup, func(groups []string) (string, bool) {
			return hideHeaderValue(restoreQuoted(groups[valueGroup], quoted, marks, func(raw string) string { return raw }))
		})
	}
	text = maskNamedValues(text, envAssignment, 0)
	text = redactKnownTokens(text)
	return restoreQuoted(text, quoted, marks, func(raw string) string {
		return redactQuoted(raw, depth)
	})
}

func hideQuoted(line string, marks quoteMarks) (string, []string) {
	var quoted []string
	text := quotedString.ReplaceAllStringFunc(line, func(raw string) string {
		if quotedOptionName.MatchString(raw) {
			return raw
		}
		quoted = append(quoted, raw)
		return marks.open + strconv.Itoa(len(quoted)-1) + marks.close
	})
	return text, quoted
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

func namedSecret(groups []string) bool {
	return namesSecret(groups[nameGroup])
}

func namesSecret(name string) bool {
	segments := strings.FieldsFunc(strings.ToLower(name), isNameSeparator)
	if strings.HasSuffix(strings.Join(segments, "-"), "cookie-jar") {
		return false
	}
	for _, segment := range segments {
		if isSecretSegment(segment) {
			return true
		}
	}
	return false
}

func isSecretSegment(segment string) bool {
	switch segment {
	case "pass", "key", "auth", "bearer", "cookie":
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
		"passphrase", "passphrases",
		"apikey", "apikeys",
		"credential", "credentials",
	}, func(suffix string) bool {
		return strings.HasSuffix(segment, suffix)
	})
}

func isNameSeparator(char rune) bool {
	return char == '-' || char == '_' || char == '.'
}

func hideHeaderValue(word string) (string, bool) {
	unquoted, offsets := unquoteWord(word)
	start := secretHeaderStart.FindStringSubmatch(unquoted)
	if len(start) == 0 || !namesSecret(start[1]) || !hasHeaderValue(unquoted[len(start[0]):]) {
		return word, false
	}
	kept := word[:offsets[len(start[0])]]
	return kept + RedactedValue + quoteLeftOpen(kept), true
}

func hasHeaderValue(rest string) bool {
	return rest != "" && !bareScheme.MatchString(rest)
}

func unquoteWord(word string) (string, []int) {
	var unquoted strings.Builder
	var offsets []int
	open := byte(0)
	for index := 0; index < len(word); index++ {
		char := word[index]
		switch {
		case open == 0 && char == '$' && index+1 < len(word) && word[index+1] == '\'':
			continue
		case char == '\\' && open != '\'' && index+1 < len(word):
			offsets = append(offsets, index)
			index++
			unquoted.WriteByte(word[index])
		case open == 0 && (char == '\'' || char == '"'):
			open = char
		case char == open:
			open = 0
		default:
			offsets = append(offsets, index)
			unquoted.WriteByte(char)
		}
	}
	return unquoted.String(), append(offsets, len(word))
}

func hidePassword(groups []string) (string, bool) {
	value := groups[valueGroup]
	user, _, found := strings.Cut(value, ":")
	if !found {
		return value, false
	}
	return user + ":" + RedactedValue + quoteLeftOpen(user), true
}

func quoteLeftOpen(text string) string {
	open := byte(0)
	for index := 0; index < len(text); index++ {
		char := text[index]
		switch {
		case char == '\\' && open != '\'':
			index++
		case open == 0 && (char == '\'' || char == '"'):
			open = char
		case char == open:
			open = 0
		}
	}
	if open == 0 {
		return ""
	}
	return string(open)
}

func redactKnownTokens(text string) string {
	return maskValues(text, knownToken, tokenGroup, always)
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

func maskNamedValues(text string, pattern *regexp.Regexp, nesting int) string {
	return replaceValues(text, pattern, valueGroup, func(groups []string) (string, bool) {
		if namedSecret(groups) {
			return RedactedValue, true
		}
		if nesting >= maxNesting {
			return "", false
		}
		value := groups[valueGroup]
		nested := maskNamedValues(maskNamedValues(value, optionEquals, nesting+1), envAssignment, nesting+1)
		return nested, nested != value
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
