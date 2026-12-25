// Package warntest provides the writers that block, the captured logs and the bounded waits shared by the tests of the warnings of a daemon.
package warntest

import (
	"bytes"
	"sync"
	"testing"
	"time"
)

const guard = 30 * time.Second

// Buffer is a buffer that several goroutines may write and read.
type Buffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

// Write appends line to the buffer.
func (b *Buffer) Write(line []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(line)
}

// String returns what was written so far.
func (b *Buffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// Gate is a writer that blocks on every write holding its marker until it is opened.
type Gate struct {
	// Out receives what went through.
	Out Buffer

	marker  string
	entered chan struct{}
	release chan struct{}
	enter   sync.Once
	open    sync.Once
}

// NewGate returns a closed gate for the writes that hold marker.
func NewGate(marker string) *Gate {
	return &Gate{marker: marker, entered: make(chan struct{}), release: make(chan struct{})}
}

// Write blocks while line holds the marker and the gate is closed, then writes it.
func (g *Gate) Write(line []byte) (int, error) {
	if bytes.Contains(line, []byte(g.marker)) {
		g.enter.Do(func() { close(g.entered) })
		<-g.release
	}
	return g.Out.Write(line)
}

// Open lets every write through.
func (g *Gate) Open() {
	g.open.Do(func() { close(g.release) })
}

// AwaitWrite waits for a write to reach the gate.
func (g *Gate) AwaitWrite(tb testing.TB) {
	tb.Helper()
	select {
	case <-g.entered:
	case <-time.After(guard):
		tb.Fatal("the warning was never written")
	}
}

// Background runs run in a goroutine and returns a channel closed when it returned.
func Background(run func()) <-chan struct{} {
	returned := make(chan struct{})
	go func() {
		defer close(returned)
		run()
	}()
	return returned
}

// Await waits for done, and fails with failure when it does not come.
func Await(tb testing.TB, done <-chan struct{}, failure string) {
	tb.Helper()
	select {
	case <-done:
	case <-time.After(guard):
		tb.Fatal(failure)
	}
}
