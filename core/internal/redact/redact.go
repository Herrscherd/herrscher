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

type rule struct {
	re   *regexp.Regexp
	repl string
}

var rules = []rule{
	{regexp.MustCompile(`([a-zA-Z][a-zA-Z0-9+.\-]*://)[^\s:/@]+:[^\s/@]+@`), `${1}` + mask + `@`},
	{regexp.MustCompile(`(?i)(bearer\s+)[A-Za-z0-9._\-~+/=]+`), `${1}` + mask},
	{regexp.MustCompile(`(?i)((?:access_)?token|password|passwd|pwd)=[^\s&"']+`), `${1}=` + mask},
	{regexp.MustCompile(`(?i)((?:^|[^a-z])(?:api_?key|key))=[^\s&"']+`), `${1}=` + mask},
	{regexp.MustCompile(`(?i)(x-api-key:[ \t]*)[^\s"']+`), `${1}` + mask},
	{regexp.MustCompile(`(?im)(^[ \t]*(?:[<>=]+[ \t]+)?(?:(?:send|recv) header:[ \t]*)?(?:proxy-)?authorization:[ \t]*(?:(?:basic|bearer|digest|negotiate|ntlm|token)[ \t]+)?)[^\s][^\r\n]*`), `${1}` + mask},
}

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

func shapeSources() []string {
	var glued, short []string
	for _, prefix := range shapePrefixes() {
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
	source   string
	compiled []*regexp.Regexp
}

// ShapeRegexps returns the matchers of the token forms masked everywhere: group 1 is the character before a token, group 2 the token. They are compiled once per declared set of shapes.
func ShapeRegexps() []*regexp.Regexp {
	sources := shapeSources()
	source := strings.Join(sources, "\n")
	shapeMemo.mu.Lock()
	defer shapeMemo.mu.Unlock()
	if shapeMemo.compiled == nil || shapeMemo.source != source {
		compiled := make([]*regexp.Regexp, 0, len(sources))
		for _, s := range sources {
			compiled = append(compiled, regexp.MustCompile(s))
		}
		shapeMemo.compiled = compiled
		shapeMemo.source = source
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

// Output masks credential-shaped substrings in b and caps the result length, trimming surrounding whitespace.
func Output(b []byte) string {
	text := strings.TrimSpace(Mask(b))
	if rs := []rune(text); len(rs) > maxOutputRunes {
		text = string(rs[:maxOutputRunes]) + TruncatedMarker
	}
	return text
}
