package host

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func writeAll(t *testing.T, buf *boundedBuffer, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if _, err := buf.Write([]byte(part)); err != nil {
			t.Fatal(err)
		}
	}
}

func TestBoundedBufferCutsOnlyAfterALineBreak(t *testing.T) {
	buf := newBoundedBuffer(10)
	writeAll(t, buf, "first\n", "second")
	if got := buf.String(); got != "second" {
		t.Fatalf("buffer = %q, want the first line cut at its break and the pending line kept", got)
	}
	if !buf.Dropped() {
		t.Fatal("a cut buffer is not reported as dropped")
	}
}

func TestBoundedBufferCutsAfterTheFirstBreakThatBringsTheTextUnderTheLimit(t *testing.T) {
	buf := newBoundedBuffer(10)
	writeAll(t, buf, "abcdef\n", "gh\n", "x\n")
	if got := buf.String(); got != "gh\nx\n" {
		t.Fatalf("buffer = %q, want the cut after the first break that fits, keeping the two short lines", got)
	}
}

func TestBoundedBufferKeepsAPendingLineUpToItsLimit(t *testing.T) {
	buf := newBoundedBuffer(10)
	writeAll(t, buf, strings.Repeat("p", 10))
	if got := buf.String(); got != strings.Repeat("p", 10) {
		t.Fatalf("buffer = %q, want the pending line whole up to the limit", got)
	}
}

func TestBoundedBufferCapsAPendingLineOneByteOverItsLimit(t *testing.T) {
	buf := newBoundedBuffer(10)
	writeAll(t, buf, strings.Repeat("p", 11))
	if got := buf.String(); len(got) > 10 {
		t.Fatalf("buffer holds %d bytes before any line break, want at most the limit 10", len(got))
	}
	if !buf.Dropped() {
		t.Fatal("a pending line one byte over the limit is not reported as dropped")
	}
	writeAll(t, buf, "\n", "ok\n")
	if got := buf.String(); got != "ok\n" {
		t.Fatalf("buffer = %q, want the line after the break of the overlong pending one readable", got)
	}
}

func TestBoundedBufferKeepsTextAndPendingTogetherWithinItsLimit(t *testing.T) {
	buf := newBoundedBuffer(10)
	writeAll(t, buf, "ab\n", strings.Repeat("p", 8))
	if got := buf.String(); got != strings.Repeat("p", 8) {
		t.Fatalf("buffer = %q, want the complete line cut once it and the pending line pass the limit 10", got)
	}
}

func TestBoundedBufferDropsAnOverlongPendingLineAndItsRestWithoutAnyBreak(t *testing.T) {
	buf := newBoundedBuffer(10)
	writeAll(t, buf, strings.Repeat("x", 25))
	if got := buf.String(); got != "" {
		t.Fatalf("buffer = %q before any line break, want nothing of a line over the limit", got)
	}
	if !buf.Dropped() {
		t.Fatal("a line over the limit is not reported as dropped")
	}
	writeAll(t, buf, "yyyy\n")
	if got := buf.String(); got != "" {
		t.Fatalf("buffer = %q, want the rest of the overlong line gone at its break", got)
	}
	writeAll(t, buf, "keep\n")
	if got := buf.String(); got != "keep\n" {
		t.Fatalf("buffer = %q, want the line after the overlong one kept", got)
	}
}

func TestBoundedBufferReplacesAnOverlongLineWithoutKeepingItsHalf(t *testing.T) {
	buf := newBoundedBuffer(4)
	writeAll(t, buf, "abcdefghijklmnop", "qrst\nuv\n")
	if got := buf.String(); got != "uv\n" {
		t.Fatalf("buffer = %q, want only the line after the overlong one", got)
	}
	if !buf.Dropped() {
		t.Fatal("an overlong line is not reported as dropped")
	}
}

func TestBoundedBufferCutOfAMultiByteRuneKeepsValidUTF8(t *testing.T) {
	buf := newBoundedBuffer(8)
	writeAll(t, buf, "ab\n", "éééé")
	if got := buf.String(); got != "éééé" || !utf8.ValidString(got) {
		t.Fatalf("buffer = %q, want the four whole runes of the pending line as valid UTF-8", got)
	}
}

func TestBoundedBufferCutNeverSplitsAMultiByteRune(t *testing.T) {
	buf := newBoundedBuffer(10)
	writeAll(t, buf, "aé\n", "bbbbbbb\n")
	if got := buf.String(); got != "bbbbbbb\n" || !utf8.ValidString(got) {
		t.Fatalf("buffer = %q, want the last whole line as valid UTF-8", got)
	}
}

func TestBoundedBufferFragmentedLineCostsNoCopyPerWrite(t *testing.T) {
	letter, lineEnd := []byte("x"), []byte("\n")
	allocs := testing.AllocsPerRun(5, func() {
		buf := newBoundedBuffer(4 << 10)
		for range 4000 {
			if _, err := buf.Write(letter); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := buf.Write(lineEnd); err != nil {
			t.Fatal(err)
		}
	})
	if allocs > 100 {
		t.Fatalf("writing one 4000-byte line one byte at a time allocated %.0f times, want amortized growth", allocs)
	}
}
