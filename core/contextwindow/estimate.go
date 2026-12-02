package contextwindow

import (
	"strings"
	"unicode/utf8"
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

// CutTokens returns the longest prefix of text whose estimate fits in tokens, cut at a line
// boundary and never inside a rune. It returns "" when tokens is not positive.
func CutTokens(text string, tokens int) string {
	if tokens <= 0 {
		return ""
	}
	limit := BytesForTokens(tokens)
	if len(text) <= limit {
		return text
	}
	kept := text[:limit]
	if line := strings.LastIndexByte(kept, '\n'); line >= 0 {
		kept = kept[:line]
	}
	for kept != "" && !utf8.RuneStart(text[len(kept)]) {
		kept = kept[:len(kept)-1]
	}
	return kept
}
