package presence

import (
	"context"
	"maps"
	"slices"
	"sync"

	"github.com/Herrscherd/herrscher/core/internal/session/pause"
)

type recordBook struct {
	mu       sync.Mutex
	sessions map[string]Session
	rooms    map[string][]*testRoom

	furnish  func(name string) *testRoom
	refuse   func(name string) error
	claim    func(name string) (func(), error)
	reserve  func(ctx context.Context, name string) (Place, error)
	keep     func(name, conversation string) error
	unsaved  error
	released int
}

func (b *recordBook) put(sess Session) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.sessions[sess.Name] = sess
}

func (b *recordBook) change(name string, alter func(*Session)) {
	b.mu.Lock()
	defer b.mu.Unlock()
	sess := b.sessions[name]
	delete(b.sessions, name)
	alter(&sess)
	b.sessions[sess.Name] = sess
}

func (b *recordBook) archive(name string) {
	b.change(name, func(sess *Session) { sess.Archived = true })
}

func (b *recordBook) unarchive(name string) {
	b.change(name, func(sess *Session) { sess.Archived = false })
}

func (b *recordBook) rename(oldName, newName string) {
	b.change(oldName, func(sess *Session) { sess.Name = newName })
}

func (b *recordBook) remove(name string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.sessions, name)
}

func (b *recordBook) openable(sess Session) Session {
	sess.Bridge.Name = sess.Name
	sess.Bridge.Incarnation = sess.Incarnation
	sess.Open = func(context.Context) (Room, error) { return b.open(sess.Name) }
	return sess
}

func (b *recordBook) open(name string) (Room, error) {
	if b.refuse != nil {
		if err := b.refuse(name); err != nil {
			return nil, err
		}
	}
	room := newRoom()
	if b.furnish != nil {
		room = b.furnish(name)
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.rooms[name] = append(b.rooms[name], room)
	return room, nil
}

func (b *recordBook) opened(name string) []*testRoom {
	b.mu.Lock()
	defer b.mu.Unlock()
	return slices.Clone(b.rooms[name])
}

func (b *recordBook) lastRoom(name string) *testRoom {
	rooms := b.opened(name)
	return rooms[len(rooms)-1]
}

func (b *recordBook) Find(name string) (Session, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	sess, recorded := b.sessions[name]
	return b.openable(sess), recorded
}

func (b *recordBook) FindAt(name, conversation string) (Session, bool) {
	sess, recorded := b.Find(name)
	sess.Bridge.ResumeToken = conversation
	return sess, recorded
}

func (b *recordBook) All() []Session {
	b.mu.Lock()
	defer b.mu.Unlock()
	all := make([]Session, 0, len(b.sessions))
	for _, name := range slices.Sorted(maps.Keys(b.sessions)) {
		all = append(all, b.openable(b.sessions[name]))
	}
	return all
}

func (b *recordBook) KeepConversation(name, conversation string) error {
	if b.keep != nil {
		return b.keep(name, conversation)
	}
	b.change(name, func(sess *Session) { sess.Bridge.ResumeToken = conversation })
	return nil
}

func (b *recordBook) Hold(name string, reason pause.Reason) error {
	b.change(name, func(sess *Session) {
		if sess.Paused == 0 {
			sess.Paused = reason
		}
	})
	return b.unsaved
}

func (b *recordBook) Lift(name string, reason pause.Reason) error {
	b.change(name, func(sess *Session) {
		if sess.Paused == reason {
			sess.Paused = 0
		}
	})
	return b.unsaved
}

func (b *recordBook) ClaimFolder(name string) (func(), error) {
	if b.claim != nil {
		return b.claim(name)
	}
	return func() {}, nil
}

func (b *recordBook) Reserve(ctx context.Context, name string) (Place, error) {
	if b.reserve != nil {
		return b.reserve(ctx, name)
	}
	return &testPlace{book: b, name: name}, nil
}

func (b *recordBook) releases() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.released
}

type testPlace struct {
	book    *recordBook
	name    string
	unsaved error
}

func (p *testPlace) Reopen() error {
	if p.unsaved != nil {
		return p.unsaved
	}
	p.book.unarchive(p.name)
	return nil
}

func (p *testPlace) Release() {
	p.book.mu.Lock()
	defer p.book.mu.Unlock()
	p.book.released++
}
