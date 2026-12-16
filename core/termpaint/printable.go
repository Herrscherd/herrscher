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

const (
	arabicLetterMark                     = 0x061c
	leftToRightMark                      = 0x200e
	rightToLeftMark                      = 0x200f
	lineSeparator                        = 0x2028
	rightToLeftOverride                  = 0x202e
	leftToRightIsolate                   = 0x2066
	popDirectionalIsolate                = 0x2069
	softHyphen                           = 0x00ad
	mongolianVowelSeparator              = 0x180e
	zeroWidthSpace                       = 0x200b
	wordJoiner                           = 0x2060
	invisiblePlus                        = 0x2064
	inhibitSymmetricSwapping             = 0x206a
	nominalDigitShapes                   = 0x206f
	zeroWidthNoBreakSpace                = 0xfeff
	interlinearAnnotationAnchor          = 0xfff9
	interlinearAnnotationTerminator      = 0xfffb
	egyptianHieroglyphVerticalJoiner     = 0x13430
	egyptianHieroglyphEndWalledEnclosure = 0x1343f
	shorthandFormatLetterOverlap         = 0x1bca0
	shorthandFormatUpStep                = 0x1bca3
	musicalSymbolBeginBeam               = 0x1d173
	musicalSymbolEndPhrase               = 0x1d17a
	languageTag                          = 0xe0001
	tagSpace                             = 0xe0020
	cancelTag                            = 0xe007f
	unassignedTagBlockStart              = 0xe0000
	unassignedTagBlockLow                = 0xe0002
	unassignedTagBlockHigh               = 0xe001f
	unassignedSpecialsFirst              = 0xfff0
	unassignedSpecialsLast               = 0xfff8
	unassignedInvisibleOperator          = 0x2065
	unassignedTagTailFirst               = 0xe0080
	unassignedTagTailLast                = 0xe00ff
	unassignedPlane14TailFirst           = 0xe01f0
	unassignedPlane14TailLast            = 0xe0fff
	hangulChoseongFiller                 = 0x115f
	hangulJungseongFiller                = 0x1160
	braillePatternBlank                  = 0x2800
	hangulFiller                         = 0x3164
	halfwidthHangulFiller                = 0xffa0
	egyptianHieroglyphFullBlank          = 0x13441
	egyptianHieroglyphHalfBlank          = 0x13442
)

type runeRange struct {
	first rune
	last  rune
}

var bidiControlRanges = []runeRange{
	{first: arabicLetterMark, last: arabicLetterMark},
	{first: leftToRightMark, last: rightToLeftMark},
	{first: lineSeparator, last: rightToLeftOverride},
	{first: leftToRightIsolate, last: popDirectionalIsolate},
}

var invisibleFormatRanges = []runeRange{
	{first: softHyphen, last: softHyphen},
	{first: mongolianVowelSeparator, last: mongolianVowelSeparator},
	{first: zeroWidthSpace, last: zeroWidthSpace},
	{first: wordJoiner, last: invisiblePlus},
	{first: inhibitSymmetricSwapping, last: nominalDigitShapes},
	{first: zeroWidthNoBreakSpace, last: zeroWidthNoBreakSpace},
	{first: interlinearAnnotationAnchor, last: interlinearAnnotationTerminator},
	{first: egyptianHieroglyphVerticalJoiner, last: egyptianHieroglyphEndWalledEnclosure},
	{first: shorthandFormatLetterOverlap, last: shorthandFormatUpStep},
	{first: musicalSymbolBeginBeam, last: musicalSymbolEndPhrase},
	{first: languageTag, last: languageTag},
	{first: tagSpace, last: cancelTag},
}

var unassignedIgnorableRanges = []runeRange{
	{first: unassignedTagBlockStart, last: unassignedTagBlockStart},
	{first: unassignedTagBlockLow, last: unassignedTagBlockHigh},
	{first: unassignedSpecialsFirst, last: unassignedSpecialsLast},
	{first: unassignedInvisibleOperator, last: unassignedInvisibleOperator},
	{first: unassignedTagTailFirst, last: unassignedTagTailLast},
	{first: unassignedPlane14TailFirst, last: unassignedPlane14TailLast},
}

var invisibleFillerRanges = []runeRange{
	{first: hangulChoseongFiller, last: hangulJungseongFiller},
	{first: braillePatternBlank, last: braillePatternBlank},
	{first: hangulFiller, last: hangulFiller},
	{first: halfwidthHangulFiller, last: halfwidthHangulFiller},
	{first: egyptianHieroglyphFullBlank, last: egyptianHieroglyphHalfBlank},
}

// Printed is text that has been through [Escape] or [EscapeLines], so it never carries a raw control to a terminal, except the line feeds and tabulations of [EscapeLines].
type Printed struct {
	text string
}

// Escape returns text with every control, bidirectional control, invisible format character, unassigned default-ignorable code point, blank filler and invalid byte written as its Go escape; ZWJ and ZWNJ, which shape text, and the prefixed concatenation marks, which have a visible glyph, are kept.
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
	return unicode.IsControl(char) || inAnyRange(char, bidiControlRanges) || inAnyRange(char, invisibleFormatRanges) || inAnyRange(char, unassignedIgnorableRanges) || inAnyRange(char, invisibleFillerRanges)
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
