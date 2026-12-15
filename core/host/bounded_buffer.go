package host

import (
	"bytes"
	"sync"
)

type boundedBuffer struct {
	mu         sync.Mutex
	limit      int
	text       []byte
	pending    []byte
	dropped    bool
	discarding bool
}

func newBoundedBuffer(limit int) *boundedBuffer {
	return &boundedBuffer{limit: limit}
}

func (b *boundedBuffer) Write(data []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	written := len(data)
	for len(data) > 0 {
		end := bytes.IndexByte(data, '\n')
		switch {
		case b.discarding:
			if end < 0 {
				return written, nil
			}
			b.discarding = false
			data = data[end+1:]
		case end < 0:
			b.appendPending(data)
			data = nil
		default:
			b.completeLine(data[:end+1])
			data = data[end+1:]
		}
	}
	return written, nil
}

func (b *boundedBuffer) appendPending(data []byte) {
	if len(b.pending)+len(data) > 2*b.limit {
		b.overflow()
		return
	}
	b.pending = append(b.pending, data...)
	b.trim()
}

func (b *boundedBuffer) completeLine(part []byte) {
	if len(b.pending)+len(part) > b.limit {
		b.pending = b.pending[:0]
		b.text = b.text[:0]
		b.dropped = true
		return
	}
	b.text = append(b.text, b.pending...)
	b.text = append(b.text, part...)
	b.pending = b.pending[:0]
	b.trim()
}

func (b *boundedBuffer) overflow() {
	b.pending = b.pending[:0]
	b.text = b.text[:0]
	b.dropped = true
	b.discarding = true
}

func (b *boundedBuffer) trim() {
	for len(b.text) > 0 && len(b.text)+len(b.pending) > b.limit {
		cut := bytes.IndexByte(b.text, '\n') + 1
		b.text = b.text[cut:]
		b.dropped = true
	}
}

func (b *boundedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return string(b.text) + string(b.pending)
}

func (b *boundedBuffer) Dropped() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.dropped
}
