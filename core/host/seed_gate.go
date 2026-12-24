package host

import (
	"io"
	"sync"

	"github.com/Herrscherd/herrscher/core/clitext"
)

type seedGate struct {
	mu        sync.Mutex
	deliverMu sync.Mutex
	closed    bool
	inflight  sync.WaitGroup
	refused   map[clitext.Key]bool
	session   string
	messages  *clitext.Messages
	warn      io.Writer
	language  languageSource
}

func newSeedGate(messages *clitext.Messages, session string, warn io.Writer, language languageSource) *seedGate {
	return &seedGate{refused: make(map[clitext.Key]bool), messages: messages, session: session, warn: warn, language: language}
}

func (g *seedGate) admit(lateKey clitext.Key, deliver func()) {
	g.mu.Lock()
	if !g.closed {
		g.inflight.Add(1)
		g.mu.Unlock()
		defer g.inflight.Done()
		g.deliverMu.Lock()
		defer g.deliverMu.Unlock()
		deliver()
		return
	}
	first := !g.refused[lateKey]
	g.refused[lateKey] = true
	g.mu.Unlock()
	if first {
		warnLive(g.messages, g.warn, g.language, lateKey, map[string]any{clitext.ParamName: g.session})
	}
}

func (g *seedGate) shut() {
	g.mu.Lock()
	g.closed = true
	g.mu.Unlock()
	g.inflight.Wait()
}
