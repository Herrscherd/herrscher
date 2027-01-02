package mcpweight

import (
	"encoding/base64"
	"net/url"
	"regexp"
	"strings"
)

const (
	svgDataPrefix = "data:image/svg+xml"
	maxIconBytes  = 8 << 10
	maxIconURILen = 4 * maxIconBytes
)

var (
	activeMarkup      = regexp.MustCompile(`(?i)<script|<foreignobject|\son[a-z]+\s*=`)
	externalReference = regexp.MustCompile(`(?i)(href\s*=\s*|url\(\s*)["']?[^#\s"')]`)
)

func iconOf(icons []icon) string {
	for _, candidate := range icons {
		if text, ok := svgText(candidate.Src); ok {
			return text
		}
	}
	return ""
}

func svgText(src string) (string, bool) {
	if len(src) > maxIconURILen || !strings.HasPrefix(src, svgDataPrefix) {
		return "", false
	}
	params, body, found := strings.Cut(src[len(svgDataPrefix):], ",")
	if !found || (params != "" && !strings.HasPrefix(params, ";")) {
		return "", false
	}
	text, ok := decodeBody(params, body)
	if !ok || len(text) > maxIconBytes || !strings.Contains(strings.ToLower(text), "<svg") || unsafeSVG(text) {
		return "", false
	}
	return text, true
}

func decodeBody(params, body string) (string, bool) {
	if strings.HasSuffix(params, ";base64") {
		decoded, err := base64.StdEncoding.DecodeString(body)
		return string(decoded), err == nil
	}
	text, err := url.PathUnescape(body)
	return text, err == nil
}

func unsafeSVG(text string) bool {
	return activeMarkup.MatchString(text) || externalReference.MatchString(text)
}
