package host

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"sync"
	"sync/atomic"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/protocol"

	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/outbox"
)

type wireEvent = protocol.EventFrame

func marshalSessionEvent(session string, event contracts.Event) ([]byte, error) {
	return marshalWireEvent(wireEvent{Session: session, Event: event})
}

func marshalWireEvent(stamped wireEvent) ([]byte, error) {
	stamped.Protocol = protocol.Version
	payload, err := json.Marshal(stamped)
	if err != nil {
		return nil, err
	}
	return append(payload, '\n'), nil
}

const subscriberBuffer = 256

const publishWriteTimeout = 2 * time.Second

const (
	cursorWait  = 200 * time.Millisecond
	cursorBytes = 1024
)

type subscriber struct {
	conn       net.Conn
	ch         chan []byte
	priorityMu sync.Mutex
	priority   [][]byte
	dropped    atomic.Bool
}

type eventSocket struct {
	mu      sync.Mutex
	subs    map[*subscriber]struct{}
	closed  bool
	journal *eventJournal
	now     func() time.Time
}

func newEventSocket() *eventSocket {
	return newJournaledEventSocket(newEventJournal())
}

func newJournaledEventSocket(journal *eventJournal) *eventSocket {
	return &eventSocket{subs: make(map[*subscriber]struct{}), journal: journal, now: time.Now}
}

func (s *eventSocket) add(conn net.Conn) {
	s.attach(conn, func() {})
}

func (s *eventSocket) attach(conn net.Conn, onHangUp func()) (func(), <-chan struct{}) {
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
	upTo := s.journal.current()
	s.mu.Unlock()
	go func() {
		defer close(done)
		s.serve(sub, upTo, onHangUp)
	}()
	return func() { s.remove(sub) }, done
}

func (s *eventSocket) serve(sub *subscriber, upTo uint64, onHangUp func()) {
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
		if sub.dropped.Swap(false) && !sub.write(wireEvent{Event: contracts.Event{T: eventwire.EventGap, Value: eventwire.GapDropped}}) {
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

type cursorOutcome int

const (
	cursorAbsent cursorOutcome = iota
	cursorSilent
	cursorGiven
	cursorUnreadable
)

func (s *eventSocket) catchUp(sub *subscriber, upTo uint64) (cursorOutcome, bool) {
	cursor, outcome := readCursor(sub.conn)
	switch outcome {
	case cursorAbsent, cursorSilent:
		return outcome, true
	case cursorUnreadable:
		sub.write(wireEvent{Event: contracts.Event{T: protocol.EventError, Value: string(protocol.ErrorMalformedCursor)}})
		return outcome, false
	case cursorGiven:
		return outcome, s.replay(sub, cursor, upTo)
	}
	return outcome, true
}

func (s *eventSocket) replay(sub *subscriber, cursor EventCursor, upTo uint64) bool {
	held := s.journal.catchUp(cursor, upTo)
	for idx := range held {
		if !sub.write(held[idx]) {
			return false
		}
	}
	return true
}

func readCursor(conn net.Conn) (EventCursor, cursorOutcome) {
	var cursor EventCursor
	if conn.SetReadDeadline(time.Now().Add(cursorWait)) != nil {
		return cursor, cursorAbsent
	}
	line, err := bufio.NewReader(io.LimitReader(conn, cursorBytes)).ReadBytes('\n')
	obs.LogCleanup(conn.SetReadDeadline(time.Time{}))
	var timeout net.Error
	if len(line) == 0 && errors.As(err, &timeout) && timeout.Timeout() {
		return cursor, cursorSilent
	}
	return parseCursor(line, err)
}

func parseCursor(line []byte, err error) (EventCursor, cursorOutcome) {
	var cursor EventCursor
	switch {
	case len(line) == 0:
		return cursor, cursorAbsent
	case !lineEnded(line, err) || !isJSONObject(line) || json.Unmarshal(line, &cursor) != nil:
		return cursor, cursorUnreadable
	case cursor.Session == "" && cursor.Since != nil:
		return cursor, cursorUnreadable
	case cursor.Session == "":
		return cursor, cursorAbsent
	}
	return cursor, cursorGiven
}

func lineEnded(line []byte, err error) bool {
	if err == nil {
		return true
	}
	return errors.Is(err, io.EOF) && len(line) < cursorBytes
}

func isJSONObject(line []byte) bool {
	trimmed := bytes.TrimSpace(line)
	return len(trimmed) > 0 && trimmed[0] == '{'
}

func (s *eventSocket) watchInbound(sub *subscriber, upTo uint64, awaitLate bool, onHangUp func()) {
	defer onHangUp()
	if awaitLate {
		s.awaitLateCursor(sub, upTo)
	}
	_, err := io.Copy(io.Discard, sub.conn)
	obs.LogCleanup(err)
}

func (s *eventSocket) awaitLateCursor(sub *subscriber, upTo uint64) {
	line, err := bufio.NewReader(io.LimitReader(sub.conn, cursorBytes)).ReadBytes('\n')
	obs.LogCleanup(err)
	if len(bytes.TrimSpace(line)) == 0 {
		return
	}
	cursor, outcome := parseCursor(line, err)
	if outcome == cursorUnreadable || (outcome == cursorGiven && s.journal.owes(cursor, upTo)) {
		s.flagDropped(sub)
	}
}

func (s *eventSocket) flagDropped(sub *subscriber) {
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

func (sub *subscriber) write(event wireEvent) bool {
	line, err := marshalWireEvent(event)
	return err == nil && sub.send(line)
}

func (sub *subscriber) send(line []byte) bool {
	obs.LogCleanup(sub.conn.SetWriteDeadline(time.Now().Add(publishWriteTimeout)))
	_, err := sub.conn.Write(line)
	return err == nil
}

func (sub *subscriber) enqueuePriority(line []byte) {
	sub.priorityMu.Lock()
	sub.priority = append(sub.priority, line)
	sub.priorityMu.Unlock()

	select {
	case sub.ch <- nil:
	default:
	}
}

func (sub *subscriber) next() ([]byte, bool) {
	for {
		sub.priorityMu.Lock()
		if len(sub.priority) > 0 {
			line := sub.priority[0]
			sub.priority[0] = nil
			sub.priority = sub.priority[1:]
			sub.priorityMu.Unlock()
			return line, true
		}
		sub.priorityMu.Unlock()

		line, ok := <-sub.ch
		if !ok {
			return nil, false
		}
		if line != nil || sub.dropped.Load() {
			return line, true
		}
	}
}

func (s *eventSocket) remove(sub *subscriber) {
	s.mu.Lock()
	if _, ok := s.subs[sub]; ok {
		delete(s.subs, sub)
		close(sub.ch)
	}
	s.mu.Unlock()
}

func (s *eventSocket) Publish(session string, event contracts.Event) {
	if s == nil {
		return
	}
	wire, ok := forWire(event)
	if !ok {
		return
	}
	wire.AtMillis = s.now().UnixMilli()
	s.mu.Lock()
	defer s.mu.Unlock()
	stamped := s.journal.record(session, wire)
	if len(s.subs) == 0 {
		return
	}
	line, err := marshalWireEvent(stamped)
	if err != nil {
		return
	}
	for sub := range s.subs {
		if event.Coordination != nil {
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

func forWire(event contracts.Event) (contracts.Event, bool) {
	if event.T != outbox.EventFiles {
		return event, true
	}
	value, err := outbox.WireValue(event.Value)
	if err != nil {
		slog.Warn("outbound files not published, frame unreadable", "err", err)
		return event, false
	}
	event.Value = value
	return event, true
}

func (s *eventSocket) closeAll() {
	s.mu.Lock()
	s.closed = true
	for sub := range s.subs {
		delete(s.subs, sub)
		close(sub.ch)
	}
	s.mu.Unlock()
}

func acceptEvents(ctx context.Context, listener net.Listener, socket *eventSocket) <-chan struct{} {
	released := make(chan struct{})
	go func() {
		<-ctx.Done()
		obs.CloseRead(listener)
		socket.closeAll()
		close(released)
	}()
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			socket.add(conn)
		}
	}()
	return released
}
