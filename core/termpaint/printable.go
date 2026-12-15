package termpaint

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const hexDigits = "0123456789abcdef"

const (
	nibbleShift = 4
	nibbleMask  = 0x0f

	arabicLetterMark   rune = 0x061c
	leftToRightMark    rune = 0x200e
	rightToLeftMark    rune = 0x200f
	lineSeparator      rune = 0x2028
	paragraphSeparator rune = 0x2029

	softHyphen        rune = 0x00ad
	mongolianVowelSep rune = 0x180e
	zeroWidthSpace    rune = 0x200b
	byteOrderMark     rune = 0xfeff
)

type runeRange struct {
	first rune
	last  rune
}

var bidiControlRanges = []runeRange{
	{first: 0x202a, last: 0x202e},
	{first: 0x2066, last: 0x2069},
}

var invisibleFormatRanges = []runeRange{
	{first: 0x2060, last: 0x2064},
	{first: 0x206a, last: 0x206f},
	{first: 0xfff9, last: 0xfffb},
	{first: 0x1bca0, last: 0x1bca3},
	{first: 0xe0000, last: 0xe007f},
}

// Printed is text that has been through [Escape] or [EscapeLines], so it never carries a raw control to a terminal.
type Printed struct {
	text string
}

// Escape returns text with every control, bidirectional control, invisible format character and invalid byte written as its Go escape, ZWJ and ZWNJ kept.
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
	return unicode.IsControl(char) || isBidiControl(char) || isInvisibleFormat(char)
}

func isInvisibleFormat(char rune) bool {
	switch char {
	case softHyphen, mongolianVowelSep, zeroWidthSpace, byteOrderMark:
		return true
	}
	return inAnyRange(char, invisibleFormatRanges)
}

func isBidiControl(char rune) bool {
	switch char {
	case arabicLetterMark, leftToRightMark, rightToLeftMark, lineSeparator, paragraphSeparator:
		return true
	}
	return inAnyRange(char, bidiControlRanges)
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
	quoted := strconv.QuoteRune(char)
	return quoted[1 : len(quoted)-1]
}
