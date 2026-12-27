// Package sessiontoken keeps the secrets by which the daemon recognises the processes it launched for a session.
package sessiontoken

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"sync"
)

type lease struct {
	session string
	done    <-chan struct{}
}

func (l lease) alive() bool {
	select {
	case <-l.done:
		return false
	default:
		return true
	}
}

// Book holds the token of each running session, and the tokens lent to the turns that run beside one. Its zero value is empty.
type Book struct {
	mu     sync.Mutex
	issued map[string]string
	leases map[string]lease
}

// Issue returns the token of session, the same one until the session ends.
func (b *Book) Issue(session string) string {
	b.mu.Lock()
	defer b.mu.Unlock()
	if token, ok := b.issued[session]; ok {
		return token
	}
	if b.issued == nil {
		b.issued = make(map[string]string)
	}
	token := rand.Text()
	b.issued[session] = token
	return token
}

// Lend returns a token that answers for session until ctx ends. It is empty when ctx never ends, or when allowed refuses the session.
func (b *Book) Lend(ctx context.Context, session string, allowed func(session string) bool) string {
	done := ctx.Done()
	if done == nil {
		return ""
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if !allowed(session) {
		return ""
	}
	b.dropEndedLeases()
	if b.leases == nil {
		b.leases = make(map[string]lease)
	}
	token := rand.Text()
	b.leases[token] = lease{session: session, done: done}
	return token
}

func (b *Book) dropEndedLeases() {
	for token, lent := range b.leases {
		if !lent.alive() {
			delete(b.leases, token)
		}
	}
}

// Forget revokes the token of session when ended reports that the session is over. No token is issued while it asks.
func (b *Book) Forget(session string, ended func() bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if ended() {
		delete(b.issued, session)
	}
}

// RevokeExcept revokes every token of the sessions that keep does not name.
func (b *Book) RevokeExcept(keep func(session string) bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for session := range b.issued {
		if !keep(session) {
			delete(b.issued, session)
		}
	}
	for token, lent := range b.leases {
		if !keep(lent.session) {
			delete(b.leases, token)
		}
	}
}

// Matches reports whether presented is a token that answers for session now.
func (b *Book) Matches(session, presented string) bool {
	if presented == "" {
		return false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if want, ok := b.issued[session]; ok && same(want, presented) {
		return true
	}
	for token, lent := range b.leases {
		if lent.session == session && lent.alive() && same(token, presented) {
			return true
		}
	}
	return false
}

func same(want, presented string) bool {
	return subtle.ConstantTimeCompare([]byte(want), []byte(presented)) == 1
}
