// Package boundedlines reads newline-terminated lines of a stream, skipping each line longer than a limit without holding it in memory.
package boundedlines

import (
	"bufio"
	"bytes"
	"errors"
	"io"
)

const bufferSize = 4 << 10

// Reader yields the lines of a stream, each capped at the limit it was built with.
type Reader struct {
	reader *bufio.Reader
	limit  int
}

// Line is one line read by a Reader: Data holds its content without the newline, and is nil when TooLong.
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
	var data []byte
	var size int64
	tooLong := false
	for {
		chunk, err := r.reader.ReadSlice('\n')
		size += int64(len(chunk))
		if !tooLong {
			if size > int64(r.limit) {
				tooLong, data = true, nil
			} else {
				data = append(data, chunk...)
			}
		}
		switch {
		case err == nil:
			return finish(data, size, true, tooLong), nil
		case errors.Is(err, bufio.ErrBufferFull):
			continue
		case errors.Is(err, io.EOF) && size == 0:
			return Line{}, io.EOF
		case errors.Is(err, io.EOF):
			return finish(data, size, false, tooLong), nil
		default:
			return Line{}, err
		}
	}
}

func finish(data []byte, size int64, terminated, tooLong bool) Line {
	if tooLong {
		return Line{Size: size, Terminated: terminated, TooLong: true}
	}
	return Line{Data: bytes.TrimSuffix(data, []byte{'\n'}), Size: size, Terminated: terminated}
}
