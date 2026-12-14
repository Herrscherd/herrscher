package boundedlines

import (
	"errors"
	"io"
	"runtime"
	"strings"
	"testing"
)

type repeatReader struct {
	value byte
	left  int
}

func (r *repeatReader) Read(buf []byte) (int, error) {
	if r.left == 0 {
		return 0, io.EOF
	}
	n := min(len(buf), r.left)
	for i := range n {
		buf[i] = r.value
	}
	r.left -= n
	return n, nil
}

func collect(t *testing.T, source io.Reader, limit int) []Line {
	t.Helper()
	reader := New(source, limit)
	var lines []Line
	for {
		line, err := reader.Next()
		if errors.Is(err, io.EOF) {
			return lines
		}
		if err != nil {
			t.Fatalf("Next: %v", err)
		}
		lines = append(lines, line)
	}
}

func TestNextReturnsEachLineWithItsNewline(t *testing.T) {
	lines := collect(t, strings.NewReader("a\nbb\n"), 16)

	if len(lines) != 2 {
		t.Fatalf("read %d lines, want 2", len(lines))
	}
	for index, want := range []struct {
		data string
		size int64
	}{{"a\n", 2}, {"bb\n", 3}} {
		line := lines[index]
		if string(line.Data) != want.data || line.Size != want.size || !line.Terminated || line.TooLong {
			t.Fatalf("line %d = %+v, want data %q size %d terminated", index, line, want.data, want.size)
		}
	}
}

func TestNextSkipsALineLongerThanTheLimitAndReadsOn(t *testing.T) {
	lines := collect(t, strings.NewReader("ab\nabcdef\nxy\n"), 4)

	if len(lines) != 3 {
		t.Fatalf("read %d lines, want 3", len(lines))
	}
	if string(lines[0].Data) != "ab\n" || lines[0].TooLong {
		t.Fatalf("first line = %+v, want ab", lines[0])
	}
	if !lines[1].TooLong || lines[1].Data != nil || lines[1].Size != 7 || !lines[1].Terminated {
		t.Fatalf("second line = %+v, want a skipped line of 7 bytes", lines[1])
	}
	if string(lines[2].Data) != "xy\n" || lines[2].TooLong {
		t.Fatalf("third line = %+v, want xy", lines[2])
	}
}

func TestNextJoinsALineSpanningSeveralChunksIntact(t *testing.T) {
	long := strings.Repeat("0123456789", bufferSize)
	lines := collect(t, strings.NewReader(long+"\nend\n"), len(long)+1)

	if len(lines) != 2 {
		t.Fatalf("read %d lines, want 2", len(lines))
	}
	if string(lines[0].Data) != long+"\n" || lines[0].Size != int64(len(long)+1) || lines[0].TooLong {
		t.Fatalf("long line of %d bytes not joined intact: size %d, too long %v", len(long), lines[0].Size, lines[0].TooLong)
	}
	if string(lines[1].Data) != "end\n" {
		t.Fatalf("line after the long one = %q, want end", lines[1].Data)
	}
}

func TestNextReadsALineWithinOneChunkWithoutCopying(t *testing.T) {
	reader := New(strings.NewReader(strings.Repeat("abc\n", 101)), 16)

	allocs := testing.AllocsPerRun(100, func() {
		if _, err := reader.Next(); err != nil {
			t.Fatalf("Next: %v", err)
		}
	})
	if allocs != 0 {
		t.Fatalf("Next allocated %v times per line within one chunk, want none", allocs)
	}
}

func TestNextKeepsALineExactlyAtTheLimitAndSkipsOneOverIt(t *testing.T) {
	lines := collect(t, strings.NewReader("abc\nabcd\n"), 4)

	if len(lines) != 2 {
		t.Fatalf("read %d lines, want 2", len(lines))
	}
	if lines[0].TooLong || string(lines[0].Data) != "abc\n" {
		t.Fatalf("line of 4 bytes with its newline = %+v, want it kept", lines[0])
	}
	if !lines[1].TooLong {
		t.Fatalf("line of 5 bytes with its newline = %+v, want it skipped", lines[1])
	}
}

func TestNextReturnsAnUnterminatedLastLine(t *testing.T) {
	lines := collect(t, strings.NewReader("ab\ncd"), 16)

	if len(lines) != 2 {
		t.Fatalf("read %d lines, want 2", len(lines))
	}
	if lines[1].Terminated || string(lines[1].Data) != "cd" || lines[1].Size != 2 {
		t.Fatalf("unterminated tail = %+v, want cd of 2 bytes, not terminated", lines[1])
	}
}

func TestNextReportsAnUnterminatedTailTooLongAsSkipped(t *testing.T) {
	lines := collect(t, strings.NewReader("ab\nabcdef"), 3)

	if len(lines) != 2 {
		t.Fatalf("read %d lines, want 2", len(lines))
	}
	if !lines[1].TooLong || lines[1].Terminated || lines[1].Size != 6 {
		t.Fatalf("unterminated tail too long = %+v, want skipped, not terminated, 6 bytes", lines[1])
	}
}

func TestNextStreamsALineLongerThanTheLimitWithoutHoldingIt(t *testing.T) {
	const lineLength = 32 << 20
	const maxAllocated = 16 << 20
	source := io.MultiReader(
		strings.NewReader("{\"seq\":1}\n"),
		&repeatReader{value: 'a', left: lineLength},
		strings.NewReader("\n{\"seq\":2}\n"),
	)
	reader := New(source, 64)

	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	var lines []Line
	for {
		line, err := reader.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatalf("Next: %v", err)
		}
		lines = append(lines, line)
	}
	runtime.ReadMemStats(&after)

	if allocated := after.TotalAlloc - before.TotalAlloc; allocated > maxAllocated {
		t.Fatalf("Next allocated %d bytes for a %d-byte line, want at most %d", allocated, lineLength, maxAllocated)
	}
	if len(lines) != 3 || lines[1].Size != lineLength+1 || !lines[1].TooLong {
		t.Fatalf("lines = %+v, want the long line skipped between two short ones", lines)
	}
}

func TestNextReturnsAReadFailure(t *testing.T) {
	failure := errors.New("disk gone")
	reader := New(io.MultiReader(strings.NewReader("ab\n"), errReader{failure}), 16)

	if _, err := reader.Next(); err != nil {
		t.Fatalf("first line: %v", err)
	}
	if _, err := reader.Next(); !errors.Is(err, failure) {
		t.Fatalf("Next = %v, want the read failure", err)
	}
}

type errReader struct{ err error }

func (r errReader) Read([]byte) (int, error) {
	return 0, r.err
}
