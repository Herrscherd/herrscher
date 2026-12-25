package daemonlink

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/protocol"

	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/openconn"
	"github.com/Herrscherd/herrscher/core/internal/runtimedir"
)

const (
	cursorWriteTimeout = 2 * time.Second
	eventBuffer        = 256
	lineBufferInitial  = 64 * 1024
	lineBufferMax      = 8 * 1024 * 1024
)

// Event is one line off the events socket: a turn event tagged with the session it belongs to, since one socket carries
// the stream of every session. Err is set, alone, on the last event of a stream the client refuses to read.
type Event struct {
	contracts.Event

	Session string `json:"session"`
	Seq     uint64 `json:"seq,omitempty"`
	Err     error  `json:"-"`
}

type envelope struct {
	Protocol int    `json:"protocol"`
	Session  string `json:"session"`
	Seq      uint64 `json:"seq,omitempty"`
}

// Subscribe streams the events of the daemon serving instanceID. The daemon first replays the events of cursor.Session
// that the cursor missed, ending with a caught_up event, then streams the live events of every session. The channel
// closes when ctx ends or the daemon stops.
func Subscribe(ctx context.Context, layout runtimedir.Layout, instanceID string, cursor protocol.EventCursor) (<-chan Event, error) {
	path := EventsPath(layout, instanceID)
	if path == "" {
		return nil, errInstanceUnrecorded
	}
	conn, err := Dial(ctx, layout, path)
	if err != nil {
		return nil, eventsFailure(err, path)
	}
	if err := sendCursor(conn, cursor); err != nil {
		obs.LogCleanup(conn.Close())
		return nil, &EventsError{Path: path, Cause: err}
	}
	out := make(chan Event, eventBuffer)
	stopClose := openconn.CloseOnDone(ctx, conn)
	go func() {
		defer close(out)
		defer stopClose()
		defer obs.CloseRead(conn)
		readEvents(ctx, conn, out)
	}()
	return out, nil
}

func eventsFailure(err error, path string) error {
	if _, dropped := errors.AsType[*DialError](err); dropped || IsNotRunning(err) {
		return &EventsError{Path: path, Cause: err}
	}
	return err
}

func readEvents(ctx context.Context, conn net.Conn, out chan<- Event) {
	scanner := bufio.NewScanner(conn)
	scanner.Buffer(make([]byte, 0, lineBufferInitial), lineBufferMax)
	for scanner.Scan() {
		event, err := decodeEvent(scanner.Bytes())
		if errors.Is(err, errEventProtocolMismatch) {
			deliver(ctx, out, &Event{Err: err})
			return
		}
		if err != nil {
			continue
		}
		if !deliver(ctx, out, &event) {
			return
		}
	}
}

func deliver(ctx context.Context, out chan<- Event, event *Event) bool {
	select {
	case out <- *event:
		return true
	case <-ctx.Done():
		return false
	}
}

func decodeEvent(line []byte) (Event, error) {
	var tags envelope
	if err := json.Unmarshal(line, &tags); err != nil {
		return Event{}, err
	}
	if tags.Protocol != protocol.Version {
		return Event{}, errEventProtocolMismatch
	}
	event, err := contracts.DecodeEvent(line)
	if err != nil {
		return Event{}, err
	}
	return Event{Event: event, Session: tags.Session, Seq: tags.Seq}, nil
}

func sendCursor(conn net.Conn, cursor protocol.EventCursor) error {
	line, err := json.Marshal(cursor)
	if err != nil {
		return err
	}
	if err := conn.SetWriteDeadline(time.Now().Add(cursorWriteTimeout)); err != nil {
		return err
	}
	if _, err := conn.Write(append(line, '\n')); err != nil {
		return err
	}
	return conn.SetWriteDeadline(time.Time{})
}
