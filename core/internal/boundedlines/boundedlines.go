// Package boundedlines reads newline-terminated lines of a stream, skipping each line longer than a limit without holding it in memory.
package boundedlines

import (
	"bufio"
	"errors"
	"io"
)

const bufferSize = 4 << 10

// Reader yields the lines of a stream, each capped at the limit it was built with.
type Reader struct {
	reader *bufio.Reader
	limit  int
}

// Line is one line read by a Reader: Data holds its bytes, newline included, valid only until the next call to Next, and is nil when TooLong.
type Line struct {
	Data       []byte
	Size       int64
	Terminated bool
	TooLong    bool
}

// New returns a Reader over source whose lines, newline included, are at most limit bytes long.
func New(source io.Reader, limit int) *Reader {
	return &Reader{reader: bufio.NewReaderSize(source, bufferSize), limit: limit}
}

// Next returns the next line, or io.EOF once the stream has no bytes left.
func (r *Reader) Next() (Line, error) {
	var head []byte
	var size int64
	tooLong := false
	for {
		chunk, err := r.reader.ReadSlice('\n')
		full := errors.Is(err, bufio.ErrBufferFull)
		if err != nil && !full && !errors.Is(err, io.EOF) {
			return Line{}, err
		}
		size += int64(len(chunk))
		if size == 0 {
			return Line{}, io.EOF
		}
		if size > int64(r.limit) {
			tooLong, head = true, nil
		}
		if full {
			if !tooLong {
				head = append(head, chunk...)
			}
			continue
		}
		terminated := err == nil
		if tooLong {
			return Line{Size: size, Terminated: terminated, TooLong: true}, nil
		}
		if head != nil {
			chunk = append(head, chunk...)
		}
		return Line{Data: chunk, Size: size, Terminated: terminated}, nil
	}
}
