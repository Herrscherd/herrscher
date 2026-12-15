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

	arabicLetterMark       rune = 0x061c
	leftToRightMark        rune = 0x200e
	rightToLeftMark        rune = 0x200f
	lineSeparator          rune = 0x2028
	paragraphSeparator     rune = 0x2029
	firstEmbeddingOverride rune = 0x202a
	lastEmbeddingOverride  rune = 0x202e
	firstIsolate           rune = 0x2066
	lastIsolate            rune = 0x2069

	softHyphen             rune = 0x00ad
	byteOrderMark          rune = 0xfeff
	firstInvisibleOperator rune = 0x2060
	lastInvisibleOperator  rune = 0x2064
	firstTag               rune = 0xe0000
	lastTag                rune = 0xe007f
)

// Printed is text that has been through [Escape] or [EscapeLines]. It is the only
// way to hold text that a terminal may show, so a Printed value never carries a raw
// control to it, a line feed or tabulation of an [EscapeLines] text aside.
type Printed struct {
	text string
}

// Escape returns text as a terminal shows it without obeying it: every control
// character (C0, DEL and C1) and every bidirectional control (U+202A to U+202E,
// U+2066 to U+2069, U+200E, U+200F, U+061C, U+2028, U+2029) and every invisible
// format character (U+00AD, U+FEFF, U+2060 to U+2064, U+E0000 to U+E007F) is written
// as its Go escape, so ESC reads \x1b, BEL \a, CR \r, LF \n, U+009B \u009b, RLO
// \u202e and a language tag \U000e0041, and every byte that is not valid UTF-8 reads
// \xNN. Valid text comes back unchanged, joiners included: ZWJ and ZWNJ stay.
func Escape(text string) Printed {
	return Printed{text: escapeControls(text, false)}
}

// EscapeLines is [Escape] for a text that is laid out in lines, such as an agent
// reply: line feeds and tabulations stay as they are, so the layout survives, and
// every other control or bidirectional control is written as its escape. Lipgloss
// turns a tabulation into spaces when it renders, so a kept tabulation moves nothing.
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
	case softHyphen, byteOrderMark:
		return true
	}
	return char >= firstInvisibleOperator && char <= lastInvisibleOperator || char >= firstTag && char <= lastTag
}

func isBidiControl(char rune) bool {
	switch char {
	case arabicLetterMark, leftToRightMark, rightToLeftMark, lineSeparator, paragraphSeparator:
		return true
	}
	return char >= firstEmbeddingOverride && char <= lastEmbeddingOverride || char >= firstIsolate && char <= lastIsolate
}

func controlEscape(char rune) string {
	quoted := strconv.QuoteRune(char)
	return quoted[1 : len(quoted)-1]
}
