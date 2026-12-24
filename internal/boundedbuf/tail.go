package boundedbuf

import (
	"bytes"
	"sync"
)

// Tail keeps the last whole lines written to it, at most limit bytes of them, and accepts every
// write in full. A line longer than the limit is dropped whole, so what is left never starts or
// ends in the middle of one. It may be written and read at the same time.
type Tail struct {
	mu         sync.Mutex
	limit      int
	text       []byte
	pending    []byte
	dropped    bool
	discarding bool
}

// NewTail returns a Tail that keeps at most limit bytes.
func NewTail(limit int) *Tail {
	return &Tail{limit: limit}
}

// Write keeps the end of data and drops the oldest lines over the limit.
func (t *Tail) Write(data []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	written := len(data)
	for len(data) > 0 {
		end := bytes.IndexByte(data, '\n')
		switch {
		case t.discarding:
			if end < 0 {
				return written, nil
			}
			t.discarding = false
			data = data[end+1:]
		case end < 0:
			t.appendPending(data)
			data = nil
		default:
			t.completeLine(data[:end+1])
			data = data[end+1:]
		}
	}
	return written, nil
}

func (t *Tail) appendPending(data []byte) {
	if len(t.pending)+len(data) > t.limit {
		t.overflow()
		return
	}
	t.pending = append(t.pending, data...)
	t.trim()
}

func (t *Tail) completeLine(part []byte) {
	if len(t.pending)+len(part) > t.limit {
		t.pending = t.pending[:0]
		t.text = t.text[:0]
		t.dropped = true
		return
	}
	t.text = append(t.text, t.pending...)
	t.text = append(t.text, part...)
	t.pending = t.pending[:0]
	t.trim()
}

func (t *Tail) overflow() {
	t.pending = t.pending[:0]
	t.text = t.text[:0]
	t.dropped = true
	t.discarding = true
}

func (t *Tail) trim() {
	for len(t.text) > 0 && len(t.text)+len(t.pending) > t.limit {
		cut := bytes.IndexByte(t.text, '\n') + 1
		t.text = t.text[cut:]
		t.dropped = true
	}
}

// String returns the kept lines, and the line still being written.
func (t *Tail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return string(t.text) + string(t.pending)
}

// Truncated reports whether some written bytes were dropped.
func (t *Tail) Truncated() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.dropped
}
