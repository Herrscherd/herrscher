// Package redact masks credential-shaped substrings in external command output and caps its length.
package redact

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

const maxOutputRunes = 4096

const mask = "REDACTED"

const shapeCharacter = `[A-Za-z0-9_-]`

const shapeBody = shapeCharacter + `{16,}`

const shapeAlphanumeric = `[A-Za-z0-9]`

const shapeUpper = `[A-Z]`

const shapeDigit = `[0-9]`

const shortShapeBodyMinLen = 20

// Class tells which rule read a credential value.
type Class uint8

// Class values: a token of a known shape, the password of a URL, the value of a keyed assignment, or the value of a YAML or JSON field, which Mask leaves alone.
const (
	ShapedToken Class = iota + 1
	URLUserinfo
	KeyedValue
	FieldValue
)

// Credential is a value read from a text, with the class of the rule that found it.
type Credential struct {
	Class Class
	Value string
}

type rule struct {
	re    *regexp.Regexp
	repl  string
	class Class
}

const substitution = `\$\([^)\n]*\)?|\{\{[^}\n]*(?:\}\})?`

const keyedValue = `=(?:"[^"\n]*"?|'[^'\n]*'?|(?:` + substitution + `|[^\s&"'])+)`

var rules = []rule{
	{regexp.MustCompile(`([a-zA-Z][a-zA-Z0-9+.\-]*://)[^\s:/@]+:[^\s/@]+@`), `${1}` + mask + `@`, URLUserinfo},
	{regexp.MustCompile(`(?i)(bearer[ \t]+)[A-Za-z0-9._\-~+/=]+`), `${1}` + mask, KeyedValue},
	{regexp.MustCompile(`(?i)((?:access_)?token|password|passwd|pwd)` + keyedValue), `${1}=` + mask, KeyedValue},
	{regexp.MustCompile(`(?i)((?:^|[^a-z])(?:api_?key|key))` + keyedValue), `${1}=` + mask, KeyedValue},
	{regexp.MustCompile(`(?i)(x-api-key:[ \t]*)(?:` + substitution + `|[^\s"'])+`), `${1}` + mask, KeyedValue},
	{regexp.MustCompile(`(?i)(\bauthorization:[ \t]*(?:(?:basic|bearer|digest|negotiate|ntlm|token)[ \t]+)?)[^\s][^\r\n]*`), `${1}` + mask, KeyedValue},
}

var fieldValue = regexp.MustCompile(`(?i)((?:token|password|passwd|pwd|secret|api[_-]?key|(?:access|secret|private)[_-]?key)["']?[ \t]*:[ \t]*)(?:"[^"\n]*"?|'[^'\n]*'?|(?:` + substitution + `|[^\s,"'])+)`)

// TruncatedMarker is the suffix that tells a reader a masked output was cut to its length cap.
const TruncatedMarker = "… (truncated)"

const gluedMinPrefixLen = 4

func shapePrefixes() []string {
	prefixes := []string{"xoxb-", "xoxp-", "sk-", "AKIA", "glpat-"}
	for _, shape := range contracts.Default.SecretShapes() {
		if shape.Prefix != "" && !slices.Contains(prefixes, shape.Prefix) {
			prefixes = append(prefixes, shape.Prefix)
		}
	}
	return prefixes
}

func quotedPrefixes(prefixes []string) string {
	quoted := make([]string, 0, len(prefixes))
	for _, prefix := range prefixes {
		quoted = append(quoted, regexp.QuoteMeta(prefix))
	}
	return "(?:" + strings.Join(quoted, "|") + ")"
}

func shapeAlternation(prefixes []string) string {
	return quotedPrefixes(prefixes) + shapeBody
}

func shortShapeRun(run, marker string) []string {
	alternatives := make([]string, 0, shortShapeBodyMinLen)
	for before := range shortShapeBodyMinLen - 1 {
		alternatives = append(alternatives, fmt.Sprintf("%s{%d}%s%s{%d,}%s*", run, before, marker, run, shortShapeBodyMinLen-1-before, shapeCharacter))
	}
	return append(alternatives, fmt.Sprintf("%s{%d,}%s%s*%s*", run, shortShapeBodyMinLen-1, marker, run, shapeCharacter))
}

func shortShapeBody() string {
	alternatives := append(shortShapeRun(shapeCharacter, shapeUpper), shortShapeRun(shapeAlphanumeric, shapeDigit)...)
	return "(?:" + strings.Join(alternatives, "|") + ")"
}

func shapeSources(prefixes []string) []string {
	var glued, short []string
	for _, prefix := range prefixes {
		if len(prefix) >= gluedMinPrefixLen {
			glued = append(glued, prefix)
		} else {
			short = append(short, prefix)
		}
	}
	return []string{
		`(^|(?s:.))(` + shapeAlternation(glued) + `)`,
		`(^|[^A-Za-z0-9])(` + shapeAlternation(short) + `)`,
		`(^|(?s:.))(` + quotedPrefixes(short) + shortShapeBody() + `)`,
	}
}

var shapeMemo struct {
	mu       sync.Mutex
	prefixes []string
	compiled []*regexp.Regexp
}

// ShapeRegexps returns the matchers of the token forms masked everywhere: group 1 is the character before a token, group 2 the token. They are compiled once per declared set of shapes.
func ShapeRegexps() []*regexp.Regexp {
	prefixes := shapePrefixes()
	shapeMemo.mu.Lock()
	defer shapeMemo.mu.Unlock()
	if shapeMemo.compiled == nil || !slices.Equal(shapeMemo.prefixes, prefixes) {
		sources := shapeSources(prefixes)
		compiled := make([]*regexp.Regexp, 0, len(sources))
		for _, s := range sources {
			compiled = append(compiled, regexp.MustCompile(s))
		}
		shapeMemo.compiled = compiled
		shapeMemo.prefixes = prefixes
	}
	return shapeMemo.compiled
}

// Mask masks credential-shaped substrings in b without trimming or capping it.
func Mask(b []byte) string {
	text := string(b)
	for _, r := range rules {
		text = r.re.ReplaceAllString(text, r.repl)
	}
	for _, re := range ShapeRegexps() {
		text = re.ReplaceAllString(text, `${1}`+mask)
	}
	return text
}

// Credentials returns the credential values found in b with the class of the rule that found each, so a caller can inspect them and must never display them.
func Credentials(b []byte) []Credential {
	text := string(b)
	var credentials []Credential
	for _, r := range rules {
		credentials = appendCredentials(credentials, text, r.re, r.class)
	}
	credentials = appendCredentials(credentials, text, fieldValue, FieldValue)
	for _, re := range ShapeRegexps() {
		credentials = appendCredentials(credentials, text, re, ShapedToken)
	}
	return credentials
}

func appendCredentials(credentials []Credential, text string, re *regexp.Regexp, class Class) []Credential {
	for _, match := range re.FindAllStringSubmatchIndex(text, -1) {
		if value := credentialValue(text[match[3]:match[1]], class); value != "" {
			credentials = append(credentials, Credential{Class: class, Value: value})
		}
	}
	return credentials
}

func credentialValue(raw string, class Class) string {
	switch class {
	case ShapedToken:
		return raw
	case URLUserinfo:
		return strings.TrimSuffix(raw, "@")
	case KeyedValue, FieldValue:
		return strings.Trim(strings.TrimPrefix(raw, "="), `"'`)
	}
	return ""
}

// Output masks credential-shaped substrings in b and caps the result length, trimming surrounding whitespace.
func Output(b []byte) string {
	text := strings.TrimSpace(Mask(b))
	if rs := []rune(text); len(rs) > maxOutputRunes {
		text = string(rs[:maxOutputRunes]) + TruncatedMarker
	}
	return text
}
