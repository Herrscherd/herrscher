package termpaint_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"unicode"

	"github.com/Herrscherd/herrscher/core/termpaint"
	"github.com/Herrscherd/herrscher/core/termpaint/termpainttest"
)

func escapeText(text string) string {
	return termpaint.Escape(text).String()
}

func TestPrintableWritesEveryControlCharacterAsVisibleEscape(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{name: "ESC and CSI", in: "\x1b[31mred\x1b[0m", want: `\x1b[31mred\x1b[0m`},
		{name: "OSC ended by BEL", in: "\x1b]0;title\a", want: `\x1b]0;title\a`},
		{name: "OSC 8 ended by ST", in: "\x1b]8;;https://example.test\x1b\\link", want: `\x1b]8;;https://example.test\x1b\link`},
		{name: "OSC 52 clipboard", in: "\x1b]52;c;aGk=\a", want: `\x1b]52;c;aGk=\a`},
		{name: "C1 CSI", in: "a\u009bb", want: `a\u009bb`},
		{name: "CR", in: "ab\rcd", want: `ab\rcd`},
		{name: "LF", in: "one\ntwo", want: `one\ntwo`},
		{name: "TAB", in: "a\tb", want: `a\tb`},
		{name: "DEL", in: "a\x7fb", want: `a\x7fb`},
		{name: "NUL", in: "a\x00b", want: `a\x00b`},
		{name: "invalid UTF-8 byte 0xff", in: "a\xffb", want: `a\xffb`},
		{name: "invalid UTF-8 byte 0xc3 before a non-continuation", in: "a\xc3b", want: `a\xc3b`},
		{name: "invalid UTF-8 continuation byte 0x80", in: "\x80", want: `\x80`},
		{name: "RLO bidi override", in: "a\u202eb", want: `a\u202eb`},
		{name: "LRI bidi isolate", in: "a\u2066b", want: `a\u2066b`},
		{name: "LRM and RLM marks", in: "a\u200eb\u200fc", want: `a\u200eb\u200fc`},
		{name: "ALM arabic letter mark", in: "a\u061cb", want: `a\u061cb`},
		{name: "line and paragraph separators", in: "a\u2028b\u2029c", want: `a\u2028b\u2029c`},
		{name: "ZWJ joins an emoji sequence", in: "👨\u200d👩\u200d👧", want: "👨\u200d👩\u200d👧"},
		{name: "valid UTF-8 unchanged", in: "démon ✕ ● 日本 🟢", want: "démon ✕ ● 日本 🟢"},
		{name: "replacement character unchanged", in: "a�b", want: "a�b"},
		{name: "empty", in: "", want: ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := escapeText(tc.in); got != tc.want {
				t.Errorf("Escape(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestPrintableEscapesTheBoundsOfEveryBidiRange(t *testing.T) {
	for _, char := range termpainttest.BidiControls() {
		want := fmt.Sprintf(`\u%04x`, char)
		if got := escapeText(string(char)); got != want {
			t.Errorf("Escape(U+%04X) = %q, want %q", char, got, want)
		}
	}
}

func TestPrintableLeavesTheNeighboursOfBidiControlsIntact(t *testing.T) {
	neighbours := []rune{
		0x061b,
		0x2027,
		0x2030,
		0x202f,
		0x200d,
		0x200c,
	}
	for _, char := range neighbours {
		if got := escapeText(string(char)); got != string(char) {
			t.Errorf("Escape(U+%04X) = %q, want it unchanged", char, got)
		}
	}
}

func TestPrintableWritesInvisibleFormatsAsVisibleEscapes(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{name: "soft hyphen", in: "a\u00adb", want: `a\u00adb`},
		{name: "byte order mark", in: "a\ufeffb", want: `a\ufeffb`},
		{name: "word joiner, lower bound of the operators", in: "a\u2060b", want: `a\u2060b`},
		{name: "invisible separator, upper bound of the operators", in: "a\u2064b", want: `a\u2064b`},
		{name: "language tag, lower bound of the tags", in: "a\U000e0001b", want: `a\U000e0001b`},
		{name: "cancel tag, upper bound of the tags", in: "a\U000e007fb", want: `a\U000e007fb`},
		{name: "mongolian vowel separator", in: "a\u180eb", want: `a\u180eb`},
		{name: "zero width space", in: "pass\u200bword", want: `pass\u200bword`},
		{name: "deprecated format controls, lower bound", in: "a\u206ab", want: `a\u206ab`},
		{name: "deprecated format controls, upper bound", in: "a\u206fb", want: `a\u206fb`},
		{name: "interlinear annotation, lower bound", in: "a\ufff9b", want: `a\ufff9b`},
		{name: "interlinear annotation, upper bound", in: "a\ufffbb", want: `a\ufffbb`},
		{name: "shorthand format controls, lower bound", in: "a\U0001bca0b", want: `a\U0001bca0b`},
		{name: "shorthand format controls, upper bound", in: "a\U0001bca3b", want: `a\U0001bca3b`},
		{name: "egyptian hieroglyph format controls, lower bound", in: "a\U00013430b", want: `a\U00013430b`},
		{name: "egyptian hieroglyph format controls, upper bound", in: "a\U0001343fb", want: `a\U0001343fb`},
		{name: "musical format controls, lower bound", in: "a\U0001d173b", want: `a\U0001d173b`},
		{name: "musical format controls, upper bound", in: "a\U0001d17ab", want: `a\U0001d17ab`},
		{name: "a hidden payload of tags", in: "ok\U000e0048\U000e0069", want: `ok\U000e0048\U000e0069`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := escapeText(tc.in); got != tc.want {
				t.Errorf("Escape(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestPrintableWritesInvisibleFillersAsVisibleEscapes(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{name: "hangul choseong filler, lower bound of the fillers", in: "a\u115fb", want: `a\u115fb`},
		{name: "hangul jungseong filler, upper bound of the fillers", in: "a\u1160b", want: `a\u1160b`},
		{name: "hangul filler", in: "a\u3164b", want: `a\u3164b`},
		{name: "halfwidth hangul filler", in: "a\uffa0b", want: `a\uffa0b`},
		{name: "braille pattern blank", in: "a\u2800b", want: `a\u2800b`},
		{name: "egyptian hieroglyph full blank, lower bound of the blanks", in: "a\U00013441b", want: `a\U00013441b`},
		{name: "egyptian hieroglyph half blank, upper bound of the blanks", in: "a\U00013442b", want: `a\U00013442b`},
		{name: "a message made only of fillers", in: "\u3164\u3164", want: `\u3164\u3164`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := escapeText(tc.in); got != tc.want {
				t.Errorf("Escape(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestPrintableLeavesTheNeighboursOfInvisibleFillersIntact(t *testing.T) {
	neighbours := []rune{
		0x115e,
		0x1161,
		0x3163,
		0x3165,
		0xff9f,
		0xffa1,
		0x27ff,
		0x2801,
		0x13440,
		0x13443,
	}
	for _, char := range neighbours {
		if got := escapeText(string(char)); got != string(char) {
			t.Errorf("Escape(U+%04X) = %q, want it unchanged", char, got)
		}
	}
}

func TestPrintableLeavesTheNeighboursOfInvisibleFormatsIntact(t *testing.T) {
	neighbours := []rune{
		0x200a,
		0x205f,
		0x1bca4,
	}
	for _, char := range neighbours {
		if got := escapeText(string(char)); got != string(char) {
			t.Errorf("Escape(U+%04X) = %q, want it unchanged", char, got)
		}
	}
}

func TestPrintableWritesUnassignedDefaultIgnorablesAsVisibleEscapes(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{name: "lower bound of the unassigned default ignorables", in: "a\ufff0b", want: `a\ufff0b`},
		{name: "upper bound of the unassigned default ignorables", in: "a\ufff8b", want: `a\ufff8b`},
		{name: "unassigned tag block start", in: "a\U000e0000b", want: `a\U000e0000b`},
		{name: "unassigned tag block, lower bound of the gap", in: "a\U000e0002b", want: `a\U000e0002b`},
		{name: "unassigned tag block, upper bound of the gap", in: "a\U000e001fb", want: `a\U000e001fb`},
		{name: "unassigned invisible operator between U+2064 and U+2066", in: "a\u2065b", want: `a\u2065b`},
		{name: "unassigned tag block tail, lower bound", in: "a\U000e0080b", want: `a\U000e0080b`},
		{name: "unassigned tag block tail, upper bound", in: "a\U000e00ffb", want: `a\U000e00ffb`},
		{name: "unassigned plane 14 tail, lower bound", in: "a\U000e01f0b", want: `a\U000e01f0b`},
		{name: "unassigned plane 14 tail, upper bound", in: "a\U000e0fffb", want: `a\U000e0fffb`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := escapeText(tc.in); got != tc.want {
				t.Errorf("Escape(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestPrintableLeavesTheNeighboursOfUnassignedDefaultIgnorablesIntact(t *testing.T) {
	neighbours := []rune{
		0xffee,
		0xffef,
		0xfffc,
		0xe0100,
		0xe01ef,
	}
	for _, char := range neighbours {
		if got := escapeText(string(char)); got != string(char) {
			t.Errorf("Escape(U+%04X) = %q, want it unchanged", char, got)
		}
	}
}

func TestPrintableEscapesEveryUnassignedDefaultIgnorable(t *testing.T) {
	visited := 0
	for char := rune(0); char <= unicode.MaxRune; char++ {
		if !unicode.Is(unicode.Other_Default_Ignorable_Code_Point, char) || !isUnassigned(char) {
			continue
		}
		visited++
		if got := escapeText(string(char)); got == string(char) {
			t.Errorf("Escape(U+%04X) = %q, want the unassigned default ignorable escaped", char, got)
		}
	}
	if visited == 0 {
		t.Fatal("no unassigned default ignorable found, the Unicode tables are not read")
	}
}

func isUnassigned(char rune) bool {
	assigned := []*unicode.RangeTable{unicode.L, unicode.M, unicode.N, unicode.P, unicode.S, unicode.Z, unicode.Cc, unicode.Cf, unicode.Co, unicode.Cs}
	return !slices.ContainsFunc(assigned, func(table *unicode.RangeTable) bool {
		return unicode.Is(table, char)
	})
}

func TestPrintableLeavesThePrefixedConcatenationMarksIntact(t *testing.T) {
	ranges := []struct {
		name  string
		first rune
		last  rune
	}{
		{name: "arabic number sign to arabic number mark above", first: 0x0600, last: 0x0605},
		{name: "arabic end of ayah", first: 0x06dd, last: 0x06dd},
		{name: "syriac abbreviation mark", first: 0x070f, last: 0x070f},
		{name: "arabic pound mark above to piastre mark above", first: 0x0890, last: 0x0891},
		{name: "arabic disputed end of ayah", first: 0x08e2, last: 0x08e2},
		{name: "kaithi number sign", first: 0x110bd, last: 0x110bd},
		{name: "kaithi number sign above", first: 0x110cd, last: 0x110cd},
	}
	for _, span := range ranges {
		t.Run(span.name, func(t *testing.T) {
			for char := span.first; char <= span.last; char++ {
				if got := escapeText(string(char)); got != string(char) {
					t.Errorf("Escape(U+%04X) = %q, want it unchanged", char, got)
				}
			}
		})
	}
}

func TestPrintableOutputCarriesNoControlByte(t *testing.T) {
	var in strings.Builder
	in.WriteString("\x1b]8;;x\x07\u009b\r\n\x00\x7f\xffok")
	bidi := termpainttest.BidiControls()
	for _, char := range bidi {
		in.WriteRune(char)
	}
	raw := in.String()
	got := escapeText(raw)
	for _, r := range got {
		if unicode.IsControl(r) || slices.Contains(bidi, r) {
			t.Fatalf("Escape(%q) = %q still carries control %U", raw, got, r)
		}
	}
}

func TestPrintableLinesKeepTheLayoutAndEscapeTheRest(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{name: "line feeds and tabs stay", in: "un\n\tdeux", want: "un\n\tdeux"},
		{name: "ESC on a line of its own", in: "ok\n\x1b[31mred", want: "ok\n\\x1b[31mred"},
		{name: "CR is escaped, LF is kept", in: "a\r\nb", want: `a\r` + "\n" + "b"},
		{name: "OSC and bidi on two lines", in: "\x1b]0;t\a\n\u202eb", want: "\\x1b]0;t\\a\n\\u202eb"},
		{name: "accents and emoji unchanged", in: "démon\n✕ ● 日本 🟢", want: "démon\n✕ ● 日本 🟢"},
		{name: "invalid byte", in: "a\n\xff", want: "a\n\\xff"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := termpaint.EscapeLines(tc.in).String(); got != tc.want {
				t.Errorf("EscapeLines(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestPrintableLinesCarryNoControlOtherThanLayout(t *testing.T) {
	var in strings.Builder
	in.WriteString("\x1b]8;;x\x07\u009b\r\x00\x7f\xffok\n\t")
	for _, char := range termpainttest.BidiControls() {
		in.WriteRune(char)
	}
	got := termpaint.EscapeLines(in.String()).String()
	bidi := termpainttest.BidiControls()
	for _, r := range got {
		if (unicode.IsControl(r) && r != '\n' && r != '\t') || slices.Contains(bidi, r) {
			t.Fatalf("EscapeLines carries control %U in %q", r, got)
		}
	}
}
