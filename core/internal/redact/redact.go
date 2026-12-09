// Package redact masks credential-shaped substrings in external command output and caps its length.
package redact

import (
	"regexp"
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

const maxOutputRunes = 4096

const mask = "REDACTED"

const tokenBody = `[A-Za-z0-9_-]{16,}`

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

// ShapePattern returns the regexp source of the token forms every registered plugin declares, or the empty string when none is.
func ShapePattern() string {
	shapes := contracts.Default.SecretShapes()
	prefixes := make([]string, 0, len(shapes))
	for _, shape := range shapes {
		if shape.Prefix != "" {
			prefixes = append(prefixes, regexp.QuoteMeta(shape.Prefix))
		}
	}
	if len(prefixes) == 0 {
		return ""
	}
	return "(?:" + strings.Join(prefixes, "|") + ")" + tokenBody
}

func activeRules() []rule {
	pattern := ShapePattern()
	if pattern == "" {
		return rules
	}
	return append(slices.Clone(rules), rule{regexp.MustCompile(pattern), mask})
}

// Output masks credential-shaped substrings in b and caps the result length, trimming surrounding whitespace.
func Output(b []byte) string {
	text := strings.TrimSpace(string(b))
	for _, r := range activeRules() {
		text = r.re.ReplaceAllString(text, r.repl)
	}
	if rs := []rune(text); len(rs) > maxOutputRunes {
		text = string(rs[:maxOutputRunes]) + "… (truncated)"
	}
	return text
}
