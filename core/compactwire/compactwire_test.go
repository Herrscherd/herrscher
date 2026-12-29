package compactwire

import (
	"strings"
	"testing"
	"unicode/utf8"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestLongTextIsBoundedOnTheWire(t *testing.T) {
	notice := contracts.Notice{Code: contracts.CodeHealthUnreachable, Args: []contracts.Arg{contracts.Text("Reason", strings.Repeat("x", 70<<10))}}
	got := BoundNotice(notice)
	reason, isText := got.Args[0].Value().(string)
	if !isText || len(reason) != maxTextBytes+len(truncationMark) || !strings.HasSuffix(reason, truncationMark) {
		t.Fatalf("reason = %d bytes, want %d bytes ending with %q", len(reason), maxTextBytes+len(truncationMark), truncationMark)
	}
}

func TestBoundedTextStaysValidUTF8(t *testing.T) {
	notice := contracts.Notice{Code: contracts.CodeHealthUnreachable, Args: []contracts.Arg{contracts.Text("Reason", "a"+strings.Repeat("é", 3000))}}
	reason, isText := BoundNotice(notice).Args[0].Value().(string)
	if !isText || !utf8.ValidString(reason) {
		t.Fatalf("bounded reason is not valid UTF-8: %q", reason)
	}
}

func TestBoundedTextWithoutRuneStartDoesNotPanic(t *testing.T) {
	notice := contracts.Notice{Code: contracts.CodeHealthUnreachable, Args: []contracts.Arg{contracts.Text("Reason", strings.Repeat("\x80", 4<<10+1))}}
	var got contracts.Notice
	failOnPanic(t, func() { got = BoundNotice(notice) })
	if reason, isText := got.Args[0].Value().(string); !isText || reason != truncationMark {
		t.Fatalf("reason = %q, want only the truncation mark", reason)
	}
}

func failOnPanic(t *testing.T, call func()) {
	t.Helper()
	defer func() {
		if recovered := recover(); recovered != nil {
			t.Fatalf("panic: %v", recovered)
		}
	}()
	call()
}

func TestBoundKeepsATextAtOrBelowTheLimit(t *testing.T) {
	for _, length := range []int{4095, 4096} {
		text := strings.Repeat("a", length)
		var got string
		failOnPanic(t, func() { got = Bound(text) })
		if got != text {
			t.Fatalf("Bound(%d bytes) = %d bytes, want the text unchanged", length, len(got))
		}
	}
}

func TestBoundCutsAboveTheLimitAndAppendsTheMark(t *testing.T) {
	var got string
	failOnPanic(t, func() { got = Bound(strings.Repeat("a", 4097)) })
	want := strings.Repeat("a", 4096) + "..."
	if got != want || len(got) != 4099 {
		t.Fatalf("Bound(4097 bytes) = %d bytes, want %d bytes ending with \"...\"", len(got), len(want))
	}
}

func TestBoundArgKeepsAnArgumentAtTheLimit(t *testing.T) {
	arg := contracts.Text("Reason", strings.Repeat("a", 4096))
	var got contracts.Arg
	failOnPanic(t, func() { got = boundArg(arg) })
	if got.Name() != arg.Name() || got.Kind() != arg.Kind() || got.Value() != arg.Value() {
		t.Fatalf("boundArg changed an argument of 4096 bytes: %v", got.Value())
	}
}

func TestBoundedTextCutsBeforeAFourByteRune(t *testing.T) {
	text := strings.Repeat("a", 4094) + "😀"
	notice := contracts.Notice{Code: contracts.CodeHealthUnreachable, Args: []contracts.Arg{contracts.Text("Reason", text)}}
	reason, isText := BoundNotice(notice).Args[0].Value().(string)
	want := strings.Repeat("a", 4094) + truncationMark
	if !isText || reason != want || !utf8.ValidString(reason) {
		t.Fatalf("reason = %q, want %q as valid UTF-8", reason, want)
	}
}
