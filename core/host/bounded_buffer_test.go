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
	buf := newBoundedBuffer(10, nil)
	writeAll(t, buf, "first\n", "second-line-is-long")
	if got := buf.String(); got != "second-line-is-long" {
		t.Fatalf("buffer = %q, want the first line cut at its break and the pending line kept", got)
	}
	if !buf.Dropped() {
		t.Fatal("a cut buffer is not reported as dropped")
	}
}

func TestBoundedBufferKeepsAPendingLineUpToTwiceItsLimit(t *testing.T) {
	buf := newBoundedBuffer(10, nil)
	writeAll(t, buf, strings.Repeat("p", 15))
	if got := buf.String(); got != strings.Repeat("p", 15) {
		t.Fatalf("buffer = %q, want the pending line whole under twice the limit", got)
	}
}

func TestBoundedBufferReplacesAnOverlongLineWithoutKeepingItsHalf(t *testing.T) {
	buf := newBoundedBuffer(4, nil)
	writeAll(t, buf, "abcdefghijklmnop", "qrst\nuv\n")
	if got := buf.String(); got != "uv\n" {
		t.Fatalf("buffer = %q, want only the line after the overlong one", got)
	}
	if !buf.Dropped() {
		t.Fatal("an overlong line is not reported as dropped")
	}
}

func TestBoundedBufferNeverCutsAMultiByteRune(t *testing.T) {
	buf := newBoundedBuffer(10, nil)
	writeAll(t, buf, "ab\n", "éééééééééé\n", "ok\n")
	if got := buf.String(); !utf8.ValidString(got) || got != "ok\n" {
		t.Fatalf("buffer = %q, want valid UTF-8 holding the line after the long one", got)
	}
}

func TestBoundedBufferAppliesItsTransformToThePendingLine(t *testing.T) {
	buf := newBoundedBuffer(100, strings.ToUpper)
	writeAll(t, buf, "ab", "cd")
	if got := buf.String(); got != "ABCD" {
		t.Fatalf("buffer = %q, want the transform applied to the whole pending line", got)
	}
}
