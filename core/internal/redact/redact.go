// Package redact masks credential-shaped substrings in external command output and caps its length.
package redact

import (
	"regexp"
	"slices"
	"strings"
	"sync"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

const maxOutputRunes = 4096

const mask = "REDACTED"

const shapeBody = `[A-Za-z0-9_-]{16,}`

type rule struct {
	re   *regexp.Regexp
	repl string
}

var rules = []rule{
	{regexp.MustCompile(`([a-zA-Z][a-zA-Z0-9+.\-]*://)[^\s:/@]+:[^\s/@]+@`), `${1}` + mask + `@`},
	{regexp.MustCompile(`(?i)(bearer\s+)[A-Za-z0-9._\-~+/=]+`), `${1}` + mask},
	{regexp.MustCompile(`(?i)((?:access_)?token|password|passwd|pwd)=[^\s&"']+`), `${1}=` + mask},
	{regexp.MustCompile(`(?i)((?:^|[^a-z])(?:api_?key|key))=[^\s&"']+`), `${1}=` + mask},
	{regexp.MustCompile(`(?i)(x-api-key:\s*)[^\s"']+`), `${1}` + mask},
}

// ShapePattern returns the regexp source of the token forms masked everywhere: the built-in third-party shapes plus those every registered plugin declares.
func ShapePattern() string {
	prefixes := []string{"xoxb-", "xoxp-", "sk-", "AKIA", "glpat-"}
	for _, shape := range contracts.Default.SecretShapes() {
		if shape.Prefix != "" && !slices.Contains(prefixes, shape.Prefix) {
			prefixes = append(prefixes, shape.Prefix)
		}
	}
	quoted := make([]string, 0, len(prefixes))
	for _, prefix := range prefixes {
		quoted = append(quoted, regexp.QuoteMeta(prefix))
	}
	return "(?:" + strings.Join(quoted, "|") + ")" + shapeBody
}

var shapeMemo struct {
	mu       sync.Mutex
	source   string
	compiled *regexp.Regexp
}

// ShapeRegexp returns the matcher of the token forms masked everywhere: group 1 is the character before a token, group 2 the token. It is compiled once per declared set of shapes.
func ShapeRegexp() *regexp.Regexp {
	source := `(^|[^A-Za-z0-9_])(` + ShapePattern() + `)`
	shapeMemo.mu.Lock()
	defer shapeMemo.mu.Unlock()
	if shapeMemo.compiled == nil || shapeMemo.source != source {
		shapeMemo.compiled = regexp.MustCompile(source)
		shapeMemo.source = source
	}
	return shapeMemo.compiled
}

// Output masks credential-shaped substrings in b and caps the result length, trimming surrounding whitespace.
func Output(b []byte) string {
	text := strings.TrimSpace(string(b))
	for _, r := range rules {
		text = r.re.ReplaceAllString(text, r.repl)
	}
	text = ShapeRegexp().ReplaceAllString(text, `${1}`+mask)
	if rs := []rune(text); len(rs) > maxOutputRunes {
		text = string(rs[:maxOutputRunes]) + "… (truncated)"
	}
	return text
}
