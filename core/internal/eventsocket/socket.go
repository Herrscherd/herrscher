// Package eventsocket publishes the events of the sessions to the clients connected to the events socket of the daemon.
package eventsocket

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/protocol"
	"github.com/Herrscherd/herrscher/core/internal/eventjournal"
	"github.com/Herrscherd/herrscher/core/internal/obs"
)

// Socket sends every published event to each of its subscribers, one JSON line per event, and never waits for a slow one.
type Socket struct {
	mu      sync.Mutex
	subs    map[*subscriber]struct{}
	serving bool
	closed  bool
	journal *eventjournal.Journal
	now     func() time.Time
}

// New returns a socket without subscriber that numbers what it publishes in journal and dates it with now.
func New(journal *eventjournal.Journal, now func() time.Time) *Socket {
	return &Socket{subs: make(map[*subscriber]struct{}), journal: journal, now: now}
}

// Attach subscribes conn, which it closes in the end, and calls onHangUp when the client leaves. It returns what ends the subscription and a channel closed once conn is released.
func (s *Socket) Attach(conn net.Conn, onHangUp func()) (func(), <-chan struct{}) {
	done := make(chan struct{})
	sub := &subscriber{conn: conn, ch: make(chan []byte, subscriberBuffer)}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		obs.LogCleanup(conn.Close())
		close(done)
		return func() {}, done
	}
	s.subs[sub] = struct{}{}
	upTo := s.journal.Current()
	s.mu.Unlock()
	go func() {
		defer close(done)
		s.serve(sub, upTo, onHangUp)
	}()
	return func() { s.remove(sub) }, done
}

func (s *Socket) serve(sub *subscriber, upTo uint64, onHangUp func()) {
	defer func() {
		s.remove(sub)
		obs.LogCleanup(sub.conn.Close())
	}()
	outcome, ok := s.catchUp(sub, upTo)
	if !ok {
		return
	}
	go s.watchInbound(sub, upTo, outcome == cursorSilent, onHangUp)
	for {
		line, ok := sub.next()
		if !ok {
			return
		}
		if sub.dropped.Swap(false) && !sub.write(contracts.EventFrame{Event: contracts.Event{Body: contracts.GapEvent{Reason: contracts.GapDropped}}}) {
			return
		}
		if line == nil {
			continue
		}
		if !sub.send(line) {
			return
		}
	}
}

func (s *Socket) catchUp(sub *subscriber, upTo uint64) (cursorOutcome, bool) {
	cursor, outcome := readCursor(sub.conn)
	switch outcome {
	case cursorAbsent, cursorSilent:
		return outcome, true
	case cursorUnreadable:
		sub.write(contracts.EventFrame{Event: contracts.Event{Body: contracts.ErrorEvent{Code: contracts.ErrorMalformedCursor}}})
		return outcome, false
	case cursorGiven:
		return outcome, s.replay(sub, cursor, upTo)
	}
	return outcome, true
}

func (s *Socket) replay(sub *subscriber, cursor protocol.EventCursor, upTo uint64) bool {
	held := s.journal.CatchUp(cursor, upTo)
	for idx := range held {
		if !sub.write(held[idx]) {
			return false
		}
	}
	return true
}

func (s *Socket) watchInbound(sub *subscriber, upTo uint64, awaitLate bool, onHangUp func()) {
	defer onHangUp()
	if awaitLate {
		s.awaitLateCursor(sub, upTo)
	}
	_, err := io.Copy(io.Discard, sub.conn)
	obs.LogCleanup(err)
}

func (s *Socket) awaitLateCursor(sub *subscriber, upTo uint64) {
	line, err := bufio.NewReader(io.LimitReader(sub.conn, cursorBytes)).ReadBytes('\n')
	obs.LogCleanup(err)
	if len(bytes.TrimSpace(line)) == 0 {
		return
	}
	cursor, outcome := parseCursor(line, err)
	if outcome == cursorUnreadable || (outcome == cursorGiven && s.journal.Owes(cursor, upTo)) {
		s.flagDropped(sub)
	}
}

func (s *Socket) flagDropped(sub *subscriber) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, subscribed := s.subs[sub]; !subscribed {
		return
	}
	sub.dropped.Store(true)
	select {
	case sub.ch <- nil:
	default:
	}
}

func (s *Socket) remove(sub *subscriber) {
	s.mu.Lock()
	if _, ok := s.subs[sub]; ok {
		delete(s.subs, sub)
		close(sub.ch)
	}
	s.mu.Unlock()
}

// Publish records event under session and sends it to the subscribers; a nil socket publishes nothing.
func (s *Socket) Publish(session string, event contracts.Event) {
	if s == nil {
		return
	}
	wire := forWire(event)
	wire.AtMillis = s.now().UnixMilli()
	s.mu.Lock()
	defer s.mu.Unlock()
	stamped := s.journal.Number(session, wire)
	line, err := frameLine(stamped)
	if err != nil {
		slog.Error("event not published, the codec refuses its body", "session", session, "body", fmt.Sprintf("%T", wire.Body), "err", err)
		return
	}
	s.journal.Keep(stamped)
	if len(s.subs) == 0 {
		return
	}
	_, coordination := stamped.Body.(contracts.StatusCoordinationEvent)
	for sub := range s.subs {
		if coordination {
			sub.enqueuePriority(line)
			continue
		}
		select {
		case sub.ch <- line:
		default:
			sub.dropped.Store(true)
		}
	}
}

// Close ends every subscription and refuses the next ones.
func (s *Socket) Close() {
	s.mu.Lock()
	s.closed = true
	for sub := range s.subs {
		delete(s.subs, sub)
		close(sub.ch)
	}
	s.mu.Unlock()
}

// Listening reports whether a client can hear what is published: the socket is served and not closed.
func (s *Socket) Listening() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.serving && !s.closed
}

// Serve subscribes every connection listener accepts until ctx ends, and returns a channel closed once the listener and the subscriptions are.
func (s *Socket) Serve(ctx context.Context, listener net.Listener) <-chan struct{} {
	s.mu.Lock()
	s.serving = true
	s.mu.Unlock()
	released := make(chan struct{})
	go func() {
		<-ctx.Done()
		obs.CloseRead(listener)
		s.Close()
		close(released)
	}()
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			s.Attach(conn, func() {})
		}
	}()
	return released
}
