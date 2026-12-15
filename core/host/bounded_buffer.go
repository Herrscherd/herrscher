package host

import (
	"bytes"
	"strings"
	"sync"
)

type boundedBuffer struct {
	mu         sync.Mutex
	limit      int
	transform  func(string) string
	text       string
	dropped    bool
	discarding bool
}

func newBoundedBuffer(limit int, transform func(string) string) *boundedBuffer {
	return &boundedBuffer{limit: limit, transform: transform}
}

func (b *boundedBuffer) Write(data []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	written := len(data)
	if b.discarding {
		end := bytes.IndexByte(data, '\n')
		if end < 0 {
			return written, nil
		}
		data = data[end+1:]
		b.discarding = false
	}
	b.text += string(data)
	if b.transform != nil {
		b.text = b.transform(b.text)
	}
	b.trim()
	return written, nil
}

func (b *boundedBuffer) trim() {
	if len(b.text) <= b.limit {
		return
	}
	from := len(b.text) - b.limit - 1
	if end := strings.IndexByte(b.text[from:], '\n'); end >= 0 {
		b.text = b.text[from+end+1:]
		b.dropped = true
		return
	}
	if cut := strings.LastIndexByte(b.text[:from], '\n'); cut >= 0 {
		b.text = b.text[cut+1:]
		b.dropped = true
	}
	if len(b.text) <= 2*b.limit {
		return
	}
	b.dropped = true
	b.text = ""
	b.discarding = true
}

func (b *boundedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.text
}

func (b *boundedBuffer) Dropped() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.dropped
}
