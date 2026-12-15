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
	var line pendingLine
	for {
		chunk, err := r.reader.ReadSlice('\n')
		full := errors.Is(err, bufio.ErrBufferFull)
		if err != nil && !full && !errors.Is(err, io.EOF) {
			return Line{}, err
		}
		line.count(chunk, r.limit)
		if line.size == 0 {
			return Line{}, io.EOF
		}
		if full {
			line.hold(chunk)
			continue
		}
		return line.finish(chunk, err == nil), nil
	}
}

type pendingLine struct {
	head    []byte
	size    int64
	tooLong bool
}

func (p *pendingLine) count(chunk []byte, limit int) {
	p.size += int64(len(chunk))
	if p.size > int64(limit) {
		p.tooLong, p.head = true, nil
	}
}

func (p *pendingLine) hold(chunk []byte) {
	if !p.tooLong {
		p.head = append(p.head, chunk...)
	}
}

func (p *pendingLine) finish(last []byte, terminated bool) Line {
	if p.tooLong {
		return Line{Size: p.size, Terminated: terminated, TooLong: true}
	}
	if p.head != nil {
		last = append(p.head, last...)
	}
	return Line{Data: last, Size: p.size, Terminated: terminated}
}
