package termpaint

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const hexDigits = "0123456789abcdef"

const (
	nibbleShift    = 4
	nibbleMask     = 0x0f
	quoteMarkWidth = 1
)

type runeRange struct {
	first rune
	last  rune
}

var bidiControlRanges = []runeRange{
	{first: 0x061c, last: 0x061c},
	{first: 0x200e, last: 0x200f},
	{first: 0x2028, last: 0x202e},
	{first: 0x2066, last: 0x2069},
}

var invisibleFormatRanges = []runeRange{
	{first: 0x00ad, last: 0x00ad},
	{first: 0x180e, last: 0x180e},
	{first: 0x200b, last: 0x200b},
	{first: 0x2060, last: 0x2064},
	{first: 0x206a, last: 0x206f},
	{first: 0xfeff, last: 0xfeff},
	{first: 0xfff0, last: 0xfff8},
	{first: 0xfff9, last: 0xfffb},
	{first: 0x13430, last: 0x1343f},
	{first: 0x1bca0, last: 0x1bca3},
	{first: 0x1d173, last: 0x1d17a},
	{first: 0xe0000, last: 0xe007f},
}

var invisibleFillerRanges = []runeRange{
	{first: 0x115f, last: 0x1160},
	{first: 0x2800, last: 0x2800},
	{first: 0x3164, last: 0x3164},
	{first: 0xffa0, last: 0xffa0},
	{first: 0x13441, last: 0x13442},
}

// Printed is text that has been through [Escape] or [EscapeLines], so it never carries a raw control to a terminal, except the line feeds and tabulations of [EscapeLines].
type Printed struct {
	text string
}

// Escape returns text with every control, bidirectional control, invisible format character, blank filler and invalid byte written as its Go escape; ZWJ, ZWNJ and the prefixed concatenation marks, which have a visible glyph, are kept.
func Escape(text string) Printed {
	return Printed{text: escapeControls(text, false)}
}

// EscapeLines is [Escape] for text laid out in lines: line feeds and tabulations stay as they are.
func EscapeLines(text string) Printed {
	return Printed{text: escapeControls(text, true)}
}

// String returns the escaped text, ready to paint.
func (p Printed) String() string {
	return p.text
}

func escapeControls(text string, layout bool) string {
	var out strings.Builder
	for index := 0; index < len(text); {
		char, size := utf8.DecodeRuneInString(text[index:])
		switch {
		case char == utf8.RuneError && size == 1:
			writeByteEscape(&out, text[index])
		case layout && isLayoutSpace(char):
			out.WriteRune(char)
		case isEscaped(char):
			out.WriteString(controlEscape(char))
		default:
			out.WriteString(text[index : index+size])
		}
		index += size
	}
	return out.String()
}

func writeByteEscape(out *strings.Builder, value byte) {
	out.WriteString(`\x`)
	out.WriteByte(hexDigits[value>>nibbleShift])
	out.WriteByte(hexDigits[value&nibbleMask])
}

func isLayoutSpace(char rune) bool {
	return char == '\n' || char == '\t'
}

func isEscaped(char rune) bool {
	return unicode.IsControl(char) || inAnyRange(char, bidiControlRanges) || inAnyRange(char, invisibleFormatRanges) || inAnyRange(char, invisibleFillerRanges)
}

func inAnyRange(char rune, ranges []runeRange) bool {
	for _, span := range ranges {
		if char >= span.first && char <= span.last {
			return true
		}
	}
	return false
}

func controlEscape(char rune) string {
	quoted := strconv.QuoteRuneToASCII(char)
	return quoted[quoteMarkWidth : len(quoted)-quoteMarkWidth]
}
