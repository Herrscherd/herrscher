package host

import (
	"io"
	"sync"
)

type seedGate struct {
	mu       sync.Mutex
	closed   bool
	refused  map[messageKey]bool
	session  string
	messages *hostMessages
	warn     io.Writer
	language languageSource
}

func newSeedGate(messages *hostMessages, session string, warn io.Writer, language languageSource) *seedGate {
	return &seedGate{refused: make(map[messageKey]bool), messages: messages, session: session, warn: warn, language: language}
}

func (g *seedGate) admit(lateKey messageKey, deliver func()) {
	g.mu.Lock()
	if !g.closed {
		defer g.mu.Unlock()
		deliver()
		return
	}
	first := !g.refused[lateKey]
	g.refused[lateKey] = true
	g.mu.Unlock()
	if first {
		warnLive(g.messages, g.warn, g.language, lateKey, map[string]any{nameParam: g.session})
	}
}

func (g *seedGate) shut() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.closed = true
}
