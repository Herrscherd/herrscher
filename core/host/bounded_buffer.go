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
	n := len(data)
	if b.discarding {
		end := bytes.IndexByte(data, '\n')
		if end < 0 {
			return n, nil
		}
		data = data[end+1:]
		b.discarding = false
	}
	b.text += string(data)
	if b.transform != nil {
		b.text = b.transform(b.text)
	}
	b.trim()
	return n, nil
}

func (b *boundedBuffer) trim() {
	for len(b.text) > b.limit {
		excess := len(b.text) - b.limit
		if cut := strings.LastIndexByte(b.text[:excess], '\n'); cut >= 0 {
			b.text = b.text[cut+1:]
			b.dropped = true
			continue
		}
		if len(b.text) <= 2*b.limit {
			return
		}
		b.dropped = true
		end := strings.IndexByte(b.text, '\n')
		if end < 0 {
			b.text = ""
			b.discarding = true
			return
		}
		b.text = b.text[end+1:]
	}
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
