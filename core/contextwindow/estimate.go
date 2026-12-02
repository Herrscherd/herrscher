package contextwindow

import (
	"strings"
)

const bytesPerToken = 4

// EstimateTokens estimates the tokens text takes in a context window, at about
// four bytes per token. It is a size the host announces as an estimate, never a
// count a vendor reported.
func EstimateTokens(text string) int {
	return EstimateBytes(len(text))
}

// EstimateBytes estimates the tokens of a block of size bytes, at the same four bytes per token.
func EstimateBytes(size int) int {
	return (size + bytesPerToken - 1) / bytesPerToken
}

// BytesForTokens is the largest size in bytes whose estimate fits in tokens.
func BytesForTokens(tokens int) int {
	if tokens <= 0 {
		return 0
	}
	return tokens * bytesPerToken
}

// CutTokens returns the longest prefix of text that ends at a line break and whose
// estimate fits in tokens. It returns "" when tokens is not positive or when not even
// the first line fits: a line is never cut in the middle.
func CutTokens(text string, tokens int) string {
	if tokens <= 0 {
		return ""
	}
	limit := BytesForTokens(tokens)
	if len(text) <= limit {
		return text
	}
	line := strings.LastIndexByte(text[:limit+1], '\n')
	if line < 0 {
		return ""
	}
	return text[:line]
}
